package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"payup/internal/domain"
)

var (
	ErrGroupNotFound   = errors.New("group not found")
	ErrNotFound        = errors.New("not found")
	ErrInvalidCurrency = errors.New("currency must be a recognized ISO 4217 currency code")
	ErrNotGroupOwner   = errors.New("only the group owner may perform this action")

	ErrCurrencyScaleMismatch = errors.New("currency must have the same number of decimal places as the current group currency")
)

type Store struct {
	Pool *pgxpool.Pool
}

type Member struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Role        string `json:"role,omitempty"`
	Placeholder bool   `json:"placeholder"`
}

type Account struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"emailVerified"`
	HasPassword   bool   `json:"hasPassword"`
}

var ErrEmailTaken = errors.New("an account with this email already exists")

const accountColumns = `id,name,email,email_verified_at IS NOT NULL,password_hash IS NOT NULL`

func (a *Account) scanDest() []any {
	return []any{&a.ID, &a.Name, &a.Email, &a.EmailVerified, &a.HasPassword}
}

type Group struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Currency        string   `json:"currency"`
	OwnerID         string   `json:"ownerId"`
	CurrentMemberID string   `json:"currentMemberId,omitempty"`
	Closed          bool     `json:"closed"`
	Members         []Member `json:"members"`
}

type Payer struct {
	MemberID   string `json:"memberId"`
	MinorUnits int64  `json:"minorUnits"`
}

type Expense struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	AmountMinor int64     `json:"amountMinor"`
	Currency    string    `json:"currency"`
	ExpenseDate string    `json:"expenseDate"`
	CreatedBy   string    `json:"createdBy"`
	SplitMethod string    `json:"splitMethod"`
	SplitData   SplitData `json:"splitData"`
	Version     int       `json:"version"`
	Payers      []Payer   `json:"payers"`
	Shares      []Share   `json:"shares"`
}

type SplitData struct {
	ParticipantIDs []string                `json:"participantIds,omitempty"`
	ExactShares    []int64                 `json:"exactShares,omitempty"`
	Percentages    []int64                 `json:"percentages,omitempty"`
	Items          []domain.ItemAllocation `json:"items,omitempty"`
}

type Settlement struct {
	ID           string `json:"id"`
	FromMemberID string `json:"fromMemberId"`
	FromName     string `json:"fromName"`
	ToMemberID   string `json:"toMemberId"`
	ToName       string `json:"toName"`
	MinorUnits   int64  `json:"minorUnits"`
	Currency     string `json:"currency"`
	Cancelled    bool   `json:"cancelled"`
	CreatedAt    string `json:"createdAt"`
}

type ReceiptDraft struct {
	ID                   string                  `json:"id"`
	FileName             string                  `json:"fileName"`
	OCRText              string                  `json:"ocrText"`
	SuggestedDescription string                  `json:"suggestedDescription"`
	SuggestedAmountMinor int64                   `json:"suggestedAmountMinor"`
	Items                []ReceiptItemSuggestion `json:"items"`
	Engine               string                  `json:"engine"`
	DetectedCurrency     string                  `json:"detectedCurrency,omitempty"`
	Status               string                  `json:"status"`
	CreatedAt            string                  `json:"createdAt"`
}

type ReceiptItemSuggestion struct {
	Description string `json:"description"`
	AmountMinor int64  `json:"amountMinor"`
}

type Share = domain.Share

func New(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{Pool: pool}, nil
}

func (s *Store) CreateGroup(ctx context.Context, id, name, currency, ownerID, ownerAccountID, ownerName string, memberNames []string) (Group, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Group{}, err
	}
	defer tx.Rollback(ctx)

	if strings.TrimSpace(ownerName) == "" {
		return Group{}, fmt.Errorf("owner name is required")
	}
	if strings.TrimSpace(name) == "" {
		return Group{}, fmt.Errorf("group name is required")
	}
	currency, err = normalizeCurrency(currency)
	if err != nil {
		return Group{}, err
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO groups(id,name,currency) VALUES ($1,$2,$3)`,
		id, strings.TrimSpace(name), currency,
	); err != nil {
		return Group{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO members(id,name,account_id,group_id,role) VALUES ($1,$2,$3,$4,'owner')`,
		ownerID, strings.TrimSpace(ownerName), ownerAccountID, id,
	); err != nil {
		return Group{}, err
	}

	members := []Member{{ID: ownerID, Name: strings.TrimSpace(ownerName), Role: "owner"}}
	for i, rawName := range memberNames {
		name := strings.TrimSpace(rawName)
		if name == "" {
			continue
		}
		memberID := fmt.Sprintf("member-%s-%d", id, i+1)
		if _, err := tx.Exec(ctx, `INSERT INTO members(id,name,group_id,role) VALUES($1,$2,$3,'member')`, memberID, name, id); err != nil {
			return Group{}, err
		}
		members = append(members, Member{ID: memberID, Name: name, Role: "member", Placeholder: true})
	}

	if err := tx.Commit(ctx); err != nil {
		return Group{}, err
	}
	return Group{ID: id, Name: strings.TrimSpace(name), Currency: currency, OwnerID: ownerID, CurrentMemberID: ownerID, Members: members}, nil
}

func normalizeCurrency(value string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(value))
	if _, err := domain.CurrencyDigits(code); err != nil || code == "XXX" {
		return "", ErrInvalidCurrency
	}
	return code, nil
}

func (s *Store) UpdateGroupCurrency(ctx context.Context, groupID, updatedBy, value string) (string, error) {
	code, err := normalizeCurrency(value)
	if err != nil {
		return "", err
	}

	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var currentCurrency string
	if err := tx.QueryRow(ctx, `SELECT currency FROM groups WHERE id=$1 FOR UPDATE`, groupID).Scan(&currentCurrency); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrGroupNotFound
		}
		return "", err
	}
	var ownerID string
	if err := tx.QueryRow(ctx, `
		SELECT id FROM members WHERE group_id=$1 AND role='owner' AND active=TRUE FOR UPDATE
	`, groupID).Scan(&ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotGroupOwner
		}
		return "", err
	}
	if ownerID != updatedBy {
		return "", ErrNotGroupOwner
	}
	oldDigits, err := domain.CurrencyDigits(currentCurrency)
	if err != nil {
		return "", err
	}
	newDigits, err := domain.CurrencyDigits(code)
	if err != nil {
		return "", ErrInvalidCurrency
	}
	if oldDigits != newDigits {
		return "", ErrCurrencyScaleMismatch
	}
	if _, err := tx.Exec(ctx, `UPDATE groups SET currency=$1 WHERE id=$2`, code, groupID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE expenses SET currency=$1 WHERE group_id=$2`, code, groupID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE settlements SET currency=$1 WHERE group_id=$2`, code, groupID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return code, nil
}

func (s *Store) DeleteGroup(ctx context.Context, groupID, deletedBy string) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var existingGroupID string
	if err := tx.QueryRow(ctx, `SELECT id FROM groups WHERE id=$1 FOR UPDATE`, groupID).Scan(&existingGroupID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGroupNotFound
		}
		return err
	}
	var ownerID string
	if err := tx.QueryRow(ctx, `
		SELECT id FROM members WHERE group_id=$1 AND role='owner' AND active=TRUE FOR UPDATE
	`, groupID).Scan(&ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotGroupOwner
		}
		return err
	}
	if ownerID != deletedBy {
		return ErrNotGroupOwner
	}
	if _, err := tx.Exec(ctx, `DELETE FROM group_invites WHERE group_id=$1`, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM receipt_drafts WHERE group_id=$1`, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM settlements WHERE group_id=$1`, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM expenses WHERE group_id=$1`, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM members WHERE group_id=$1`, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM groups WHERE id=$1`, groupID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ListGroups(ctx context.Context, memberID string) ([]Group, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT g.id,g.name,g.currency,owner.id,g.closed,m.id
		FROM groups g
		JOIN members m ON m.group_id=g.id AND m.active=TRUE
		JOIN members owner ON owner.group_id=g.id AND owner.role='owner'
		WHERE m.account_id=$1
		ORDER BY g.created_at DESC
	`, memberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := make([]Group, 0)
	for rows.Next() {
		var group Group
		if err := rows.Scan(&group.ID, &group.Name, &group.Currency, &group.OwnerID, &group.Closed, &group.CurrentMemberID); err != nil {
			return nil, err
		}
		members, err := s.membersForGroup(ctx, group.ID)
		if err != nil {
			return nil, err
		}
		group.Members = members
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func (s *Store) IsGroupMember(ctx context.Context, groupID, accountID string) (bool, error) {
	var exists bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM members
			WHERE group_id=$1 AND account_id=$2 AND active=TRUE
		)
	`, groupID, accountID).Scan(&exists)
	return exists, err
}

func (s *Store) MemberIDForAccountGroup(ctx context.Context, groupID, accountID string) (string, error) {
	var memberID string
	err := s.Pool.QueryRow(ctx, `
		SELECT id FROM members
		WHERE group_id=$1 AND account_id=$2 AND active=TRUE
	`, groupID, accountID).Scan(&memberID)
	return memberID, err
}

func (s *Store) CreateInvite(ctx context.Context, groupID, createdBy, tokenHash, invitedEmail, placeholderMemberID string, expiresAt time.Time) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var closed bool
	if err := tx.QueryRow(ctx, `SELECT closed FROM groups WHERE id=$1 FOR UPDATE`, groupID).Scan(&closed); err != nil {
		return err
	}
	if closed {
		return fmt.Errorf("group is closed")
	}
	if err := requireGroupMembers(ctx, tx, groupID, []string{createdBy}); err != nil {
		return err
	}
	if placeholderMemberID != "" {
		if err := requireGroupMembers(ctx, tx, groupID, []string{placeholderMemberID}); err != nil {
			return fmt.Errorf("invite placeholder must be an active group member")
		}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO group_invites(token_hash,group_id,created_by,placeholder_member_id,invited_email,expires_at)
		VALUES($1,$2,$3,NULLIF($4,''),NULLIF(LOWER($5),''),$6)
	`, tokenHash, groupID, createdBy, placeholderMemberID, strings.TrimSpace(invitedEmail), expiresAt)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) AcceptInvite(ctx context.Context, tokenHash string, account Account, memberID string) (Group, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Group{}, err
	}
	defer tx.Rollback(ctx)

	var groupID, placeholderID, invitedEmail string
	err = tx.QueryRow(ctx, `
		SELECT group_id,COALESCE(placeholder_member_id,''),COALESCE(invited_email,'')
		FROM group_invites
		WHERE token_hash=$1 AND claimed_at IS NULL AND expires_at>NOW()
		FOR UPDATE
	`, tokenHash).Scan(&groupID, &placeholderID, &invitedEmail)
	if err != nil {
		return Group{}, fmt.Errorf("invite is invalid, expired, or already accepted")
	}
	if invitedEmail != "" && !strings.EqualFold(invitedEmail, account.Email) {
		return Group{}, fmt.Errorf("this invitation was sent to a different email address")
	}
	if invitedEmail != "" && !account.EmailVerified {
		return Group{}, fmt.Errorf("verify your email with a sign-in link to accept this invitation")
	}

	var closed bool
	if err := tx.QueryRow(ctx, `SELECT closed FROM groups WHERE id=$1 FOR UPDATE`, groupID).Scan(&closed); err != nil {
		return Group{}, err
	}
	if closed {
		return Group{}, fmt.Errorf("group is closed")
	}
	if placeholderID != "" {
		if err := requireGroupMembers(ctx, tx, groupID, []string{placeholderID}); err != nil {
			return Group{}, fmt.Errorf("invited placeholder is no longer an active group member")
		}
		var linkedElsewhere bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM members
				WHERE group_id=$1 AND account_id=$2 AND id<>$3 AND active=TRUE
			)
		`, groupID, account.ID, placeholderID).Scan(&linkedElsewhere); err != nil {
			return Group{}, err
		}
		if linkedElsewhere {
			return Group{}, fmt.Errorf("you are already represented by another member of this group")
		}
		tag, err := tx.Exec(ctx, `
			UPDATE members SET account_id=$1 WHERE id=$2 AND group_id=$3 AND account_id IS NULL
		`, account.ID, placeholderID, groupID)
		if err != nil {
			return Group{}, err
		}
		if tag.RowsAffected() == 0 {
			var linkedAccountID string
			if err := tx.QueryRow(ctx, `SELECT COALESCE(account_id,'') FROM members WHERE id=$1 AND group_id=$2`, placeholderID, groupID).Scan(&linkedAccountID); err != nil {
				return Group{}, err
			}
			if linkedAccountID != account.ID {
				return Group{}, fmt.Errorf("this group member is already linked to another account")
			}
		}
	} else {
		var existing bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM members
				WHERE group_id=$1 AND account_id=$2 AND active=TRUE
			)
		`, groupID, account.ID).Scan(&existing); err != nil {
			return Group{}, err
		}
		if existing {
			return Group{}, fmt.Errorf("you are already a member of this group")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO members(id,name,account_id,group_id,role) VALUES($1,$2,$3,$4,'member')
		`, memberID, account.Name, account.ID, groupID); err != nil {
			return Group{}, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE group_invites SET claimed_at=NOW() WHERE token_hash=$1`, tokenHash); err != nil {
		return Group{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Group{}, err
	}

	var group Group
	if err := s.Pool.QueryRow(ctx, `
		SELECT g.id,g.name,g.currency,owner.id,g.closed
		FROM groups g JOIN members owner ON owner.group_id=g.id AND owner.role='owner'
		WHERE g.id=$1
	`, groupID).Scan(&group.ID, &group.Name, &group.Currency, &group.OwnerID, &group.Closed); err != nil {
		return Group{}, err
	}
	group.Members, err = s.membersForGroup(ctx, groupID)
	return group, err
}

func (s *Store) SaveReceiptDraft(ctx context.Context, draft ReceiptDraft, groupID, uploadedBy string) error {
	if draft.Items == nil {
		draft.Items = []ReceiptItemSuggestion{}
	}
	items, err := json.Marshal(draft.Items)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO receipt_drafts(id,group_id,uploaded_by,file_name,ocr_text,items,suggested_description,suggested_amount_minor,engine)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, draft.ID, groupID, uploadedBy, draft.FileName, draft.OCRText, items, draft.SuggestedDescription, draft.SuggestedAmountMinor, draft.Engine)
	return err
}

func (s *Store) ListReceiptDrafts(ctx context.Context, groupID string) ([]ReceiptDraft, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id,file_name,ocr_text,items,suggested_description,suggested_amount_minor,status,created_at,engine
		FROM receipt_drafts WHERE group_id=$1 ORDER BY created_at DESC
	`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	drafts := make([]ReceiptDraft, 0)
	for rows.Next() {
		var draft ReceiptDraft
		var createdAt time.Time
		var items []byte
		if err := rows.Scan(&draft.ID, &draft.FileName, &draft.OCRText, &items, &draft.SuggestedDescription,
			&draft.SuggestedAmountMinor, &draft.Status, &createdAt, &draft.Engine); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(items, &draft.Items); err != nil {
			return nil, err
		}
		if draft.Items == nil {
			draft.Items = []ReceiptItemSuggestion{}
		}
		draft.CreatedAt = createdAt.Format(time.RFC3339)
		drafts = append(drafts, draft)
	}
	return drafts, rows.Err()
}

func (s *Store) MarkReceiptDraftUsed(ctx context.Context, groupID, draftID string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE receipt_drafts SET status='used'
		WHERE id=$1 AND group_id=$2 AND status='review'
	`, draftID, groupID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("receipt draft was not found or has already been used")
	}
	return nil
}

// DeleteReceiptDraft removes a draft scoped to its group and returns the stored
// image path (empty when none was stored). It returns ErrNotFound for unknown
// or cross-group IDs.
func (s *Store) DeleteReceiptDraft(ctx context.Context, groupID, draftID string) (string, error) {
	var filePath string
	err := s.Pool.QueryRow(ctx, `
		DELETE FROM receipt_drafts WHERE id=$1 AND group_id=$2 RETURNING file_path
	`, draftID, groupID).Scan(&filePath)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return filePath, err
}

func (s *Store) membersForGroup(ctx context.Context, groupID string) ([]Member, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id,name,role,account_id IS NULL
		FROM members
		WHERE group_id=$1 AND active=TRUE
		ORDER BY role='owner' DESC,name
	`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := make([]Member, 0)
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.ID, &member.Name, &member.Role, &member.Placeholder); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (s *Store) CreateExpense(ctx context.Context, expenseID, groupID, description, expenseDate, createdBy string, amountMinor int64, payers []Payer, participantIDs []string, splitMethod string, exact, percentages []int64, items []domain.ItemAllocation) (Expense, error) {
	if amountMinor <= 0 {
		return Expense{}, fmt.Errorf("amount must be positive")
	}
	if len(payers) == 0 || len(participantIDs) == 0 {
		return Expense{}, fmt.Errorf("payers and participants are required")
	}
	if err := validatePayers(amountMinor, payers); err != nil {
		return Expense{}, err
	}

	shares, err := domain.AllocateSplit(amountMinor, splitMethod, participantIDs, exact, percentages, items)
	if err != nil {
		return Expense{}, err
	}
	splitData, err := json.Marshal(SplitData{
		ParticipantIDs: participantIDs, ExactShares: exact, Percentages: percentages, Items: items,
	})
	if err != nil {
		return Expense{}, err
	}
	if strings.TrimSpace(description) == "" {
		return Expense{}, fmt.Errorf("description is required")
	}

	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Expense{}, err
	}
	defer tx.Rollback(ctx)

	var currency string
	var closed bool
	if err := tx.QueryRow(ctx, `SELECT currency,closed FROM groups WHERE id=$1 FOR UPDATE`, groupID).Scan(&currency, &closed); err != nil {
		return Expense{}, err
	}
	if closed {
		return Expense{}, fmt.Errorf("group is closed")
	}
	if err := requireGroupMembers(ctx, tx, groupID, append(append([]string{}, participantIDs...), payerIDs(payers)...)); err != nil {
		return Expense{}, err
	}
	if createdBy == "" {
		return Expense{}, fmt.Errorf("expense creator is required")
	}
	if err := requireGroupMembers(ctx, tx, groupID, []string{createdBy}); err != nil {
		return Expense{}, err
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO expenses(id,group_id,description,amount_minor,currency,expense_date,created_by,split_method,split_data)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		expenseID, groupID, strings.TrimSpace(description), amountMinor, currency, expenseDate, createdBy, splitMethod, splitData,
	); err != nil {
		return Expense{}, err
	}
	if err := insertExpenseAllocations(ctx, tx, expenseID, payers, shares); err != nil {
		return Expense{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Expense{}, err
	}
	return Expense{
		ID: expenseID, Description: strings.TrimSpace(description), AmountMinor: amountMinor,
		Currency: currency, ExpenseDate: expenseDate, CreatedBy: createdBy, SplitMethod: splitMethod,
		SplitData: SplitData{
			ParticipantIDs: participantIDs, ExactShares: exact, Percentages: percentages, Items: items,
		},
		Version: 1, Payers: payers, Shares: shares,
	}, nil
}

func (s *Store) UpdateExpense(ctx context.Context, expenseID, groupID, updatedBy string, expectedVersion int, description, expenseDate string, amountMinor int64, payers []Payer, participantIDs []string, splitMethod string, exact, percentages []int64, items []domain.ItemAllocation) (Expense, error) {
	shares, err := domain.AllocateSplit(amountMinor, splitMethod, participantIDs, exact, percentages, items)
	if err != nil {
		return Expense{}, err
	}
	splitData, err := json.Marshal(SplitData{
		ParticipantIDs: participantIDs, ExactShares: exact, Percentages: percentages, Items: items,
	})
	if err != nil {
		return Expense{}, err
	}
	if expectedVersion < 1 || strings.TrimSpace(description) == "" {
		return Expense{}, fmt.Errorf("a description and current expense version are required")
	}
	if err := validatePayers(amountMinor, payers); err != nil {
		return Expense{}, err
	}

	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Expense{}, err
	}
	defer tx.Rollback(ctx)

	var currency, createdBy string
	var currentVersion int
	var closed bool
	if err := tx.QueryRow(ctx, `
		SELECT e.currency,e.created_by,e.version,g.closed
		FROM expenses e JOIN groups g ON g.id=e.group_id
		WHERE e.id=$1 AND e.group_id=$2
		FOR UPDATE OF e,g
	`, expenseID, groupID).Scan(&currency, &createdBy, &currentVersion, &closed); err != nil {
		return Expense{}, err
	}
	if closed {
		return Expense{}, fmt.Errorf("group is closed")
	}
	var ownerID string
	if err := tx.QueryRow(ctx, `SELECT id FROM members WHERE group_id=$1 AND role='owner'`, groupID).Scan(&ownerID); err != nil {
		return Expense{}, err
	}
	if updatedBy != createdBy && updatedBy != ownerID {
		return Expense{}, fmt.Errorf("only the expense creator or group owner may edit it")
	}
	if currentVersion != expectedVersion {
		return Expense{}, fmt.Errorf("expense changed since it was loaded; refresh and try again")
	}
	if err := requireGroupMembers(ctx, tx, groupID, append(append([]string{}, participantIDs...), payerIDs(payers)...)); err != nil {
		return Expense{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE expenses SET description=$1,amount_minor=$2,expense_date=$3,
			split_method=$4,split_data=$5,version=version+1,updated_at=NOW()
		WHERE id=$6 AND group_id=$7
	`, strings.TrimSpace(description), amountMinor, expenseDate, splitMethod, splitData, expenseID, groupID); err != nil {
		return Expense{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM expense_payers WHERE expense_id=$1`, expenseID); err != nil {
		return Expense{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM expense_shares WHERE expense_id=$1`, expenseID); err != nil {
		return Expense{}, err
	}
	if err := insertExpenseAllocations(ctx, tx, expenseID, payers, shares); err != nil {
		return Expense{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Expense{}, err
	}
	return Expense{
		ID: expenseID, Description: strings.TrimSpace(description), AmountMinor: amountMinor,
		Currency: currency, ExpenseDate: expenseDate, CreatedBy: createdBy, SplitMethod: splitMethod,
		SplitData: SplitData{
			ParticipantIDs: participantIDs, ExactShares: exact, Percentages: percentages, Items: items,
		},
		Version: currentVersion + 1, Payers: payers, Shares: shares,
	}, nil
}

func validatePayers(total int64, payers []Payer) error {
	if total <= 0 || len(payers) == 0 {
		return fmt.Errorf("positive expense amount and at least one payer are required")
	}
	var payerTotal int64
	for _, payer := range payers {
		if payer.MinorUnits < 0 || payer.MinorUnits > total-payerTotal {
			return fmt.Errorf("payer contributions must be non-negative and total the expense")
		}
		payerTotal += payer.MinorUnits
	}
	if payerTotal != total {
		return fmt.Errorf("payer contributions must total the expense")
	}
	return nil
}

func payerIDs(payers []Payer) []string {
	ids := make([]string, len(payers))
	for i, payer := range payers {
		ids[i] = payer.MemberID
	}
	return ids
}

func insertExpenseAllocations(ctx context.Context, tx pgx.Tx, expenseID string, payers []Payer, shares []Share) error {
	for _, payer := range payers {
		if _, err := tx.Exec(ctx,
			`INSERT INTO expense_payers(expense_id,member_id,minor_units) VALUES($1,$2,$3)`,
			expenseID, payer.MemberID, payer.MinorUnits,
		); err != nil {
			return err
		}
	}
	for _, share := range shares {
		if _, err := tx.Exec(ctx,
			`INSERT INTO expense_shares(expense_id,member_id,minor_units) VALUES($1,$2,$3)`,
			expenseID, share.MemberID, share.MinorUnits,
		); err != nil {
			return err
		}
	}
	return nil
}

func requireGroupMembers(ctx context.Context, tx pgx.Tx, groupID string, memberIDs []string) error {
	if len(memberIDs) == 0 {
		return fmt.Errorf("group members are required")
	}
	seen := make(map[string]struct{}, len(memberIDs))
	uniqueIDs := make([]string, 0, len(memberIDs))
	for _, memberID := range memberIDs {
		if _, exists := seen[memberID]; exists {
			continue
		}
		seen[memberID] = struct{}{}
		uniqueIDs = append(uniqueIDs, memberID)
	}
	var count int
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM members
		WHERE group_id=$1 AND id=ANY($2) AND active=TRUE
	`, groupID, uniqueIDs).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(uniqueIDs) {
		return fmt.Errorf("all payers and participants must be active group members")
	}
	return nil
}

func (s *Store) groupCurrency(ctx context.Context, groupID string) (string, error) {
	var currency string
	err := s.Pool.QueryRow(ctx, `SELECT currency FROM groups WHERE id=$1`, groupID).Scan(&currency)
	return currency, err
}

func (s *Store) CurrencyForGroup(ctx context.Context, groupID string) (string, error) {
	return s.groupCurrency(ctx, groupID)
}

func (s *Store) ListExpenses(ctx context.Context, groupID string) ([]Expense, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id,description,amount_minor,currency,expense_date::text,created_by,split_method,split_data,version
		FROM expenses WHERE group_id=$1
		ORDER BY expense_date DESC, created_at DESC
	`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	expenses := make([]Expense, 0)
	for rows.Next() {
		var expense Expense
		var splitData []byte
		if err := rows.Scan(&expense.ID, &expense.Description, &expense.AmountMinor, &expense.Currency, &expense.ExpenseDate, &expense.CreatedBy, &expense.SplitMethod, &splitData, &expense.Version); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(splitData, &expense.SplitData); err != nil {
			return nil, err
		}
		expense.Payers, err = s.expensePayers(ctx, expense.ID)
		if err != nil {
			return nil, err
		}
		expense.Shares, err = s.expenseShares(ctx, expense.ID)
		if err != nil {
			return nil, err
		}
		expenses = append(expenses, expense)
	}
	return expenses, rows.Err()
}

func (s *Store) expensePayers(ctx context.Context, expenseID string) ([]Payer, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT member_id,minor_units FROM expense_payers WHERE expense_id=$1`, expenseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	payers := make([]Payer, 0)
	for rows.Next() {
		var payer Payer
		if err := rows.Scan(&payer.MemberID, &payer.MinorUnits); err != nil {
			return nil, err
		}
		payers = append(payers, payer)
	}
	return payers, rows.Err()
}

func (s *Store) expenseShares(ctx context.Context, expenseID string) ([]Share, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT member_id,minor_units FROM expense_shares WHERE expense_id=$1`, expenseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	shares := make([]Share, 0)
	for rows.Next() {
		var share Share
		if err := rows.Scan(&share.MemberID, &share.MinorUnits); err != nil {
			return nil, err
		}
		shares = append(shares, share)
	}
	return shares, rows.Err()
}

func (s *Store) Balances(ctx context.Context, groupID string) (map[string]int64, error) {
	balances := make(map[string]int64)
	payers, err := s.Pool.Query(ctx, `
		SELECT ep.member_id, SUM(ep.minor_units)::BIGINT
		FROM expense_payers ep
		JOIN expenses e ON e.id=ep.expense_id
		WHERE e.group_id=$1
		GROUP BY ep.member_id
	`, groupID)
	if err != nil {
		return nil, err
	}
	for payers.Next() {
		var memberID string
		var amount int64
		if err := payers.Scan(&memberID, &amount); err != nil {
			payers.Close()
			return nil, err
		}
		balances[memberID] += amount
	}
	payers.Close()

	shares, err := s.Pool.Query(ctx, `
		SELECT es.member_id, SUM(es.minor_units)::BIGINT
		FROM expense_shares es
		JOIN expenses e ON e.id=es.expense_id
		WHERE e.group_id=$1
		GROUP BY es.member_id
	`, groupID)
	if err != nil {
		return nil, err
	}
	for shares.Next() {
		var memberID string
		var amount int64
		if err := shares.Scan(&memberID, &amount); err != nil {
			shares.Close()
			return nil, err
		}
		balances[memberID] -= amount
	}
	shares.Close()

	settlements, err := s.Pool.Query(ctx, `
		SELECT from_member_id,to_member_id,minor_units
		FROM settlements WHERE group_id=$1 AND cancelled=FALSE
	`, groupID)
	if err != nil {
		return nil, err
	}
	for settlements.Next() {
		var from, to string
		var amount int64
		if err := settlements.Scan(&from, &to, &amount); err != nil {
			settlements.Close()
			return nil, err
		}
		balances[from] += amount
		balances[to] -= amount
	}
	settlements.Close()
	return balances, nil
}

func (s *Store) CreateSettlement(ctx context.Context, id, groupID, createdBy, fromMemberID, toMemberID string, minorUnits int64) error {
	if minorUnits <= 0 || fromMemberID == toMemberID {
		return fmt.Errorf("settlement amount must be positive")
	}
	currency, err := s.groupCurrency(ctx, groupID)
	if err != nil {
		return err
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var closed bool
	if err := tx.QueryRow(ctx, `SELECT closed FROM groups WHERE id=$1 FOR UPDATE`, groupID).Scan(&closed); err != nil {
		return err
	}
	if closed {
		return fmt.Errorf("group is closed")
	}
	if err := requireGroupMembers(ctx, tx, groupID, []string{createdBy, fromMemberID, toMemberID}); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO settlements(id,group_id,from_member_id,to_member_id,minor_units,currency,created_by)
		VALUES($1,$2,$3,$4,$5,$6,$7)
	`, id, groupID, fromMemberID, toMemberID, minorUnits, currency, createdBy)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ListSettlements(ctx context.Context, groupID string) ([]Settlement, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT s.id,s.from_member_id,sender.name,s.to_member_id,recipient.name,
			s.minor_units,s.currency,s.cancelled,s.created_at
		FROM settlements s
		JOIN members sender ON sender.id=s.from_member_id
		JOIN members recipient ON recipient.id=s.to_member_id
		WHERE s.group_id=$1
		ORDER BY s.created_at DESC
	`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	settlements := make([]Settlement, 0)
	for rows.Next() {
		var settlement Settlement
		var createdAt time.Time
		if err := rows.Scan(
			&settlement.ID, &settlement.FromMemberID, &settlement.FromName,
			&settlement.ToMemberID, &settlement.ToName, &settlement.MinorUnits,
			&settlement.Currency, &settlement.Cancelled, &createdAt,
		); err != nil {
			return nil, err
		}
		settlement.CreatedAt = createdAt.Format(time.RFC3339)
		settlements = append(settlements, settlement)
	}
	return settlements, rows.Err()
}

func (s *Store) RequestMagicLink(ctx context.Context, email, tokenHash string, expiresAt time.Time) (Account, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback(ctx)

	account := Account{
		ID:    "account-" + tokenHash[:24],
		Name:  strings.SplitN(email, "@", 2)[0],
		Email: email,
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO accounts(id,name,email) VALUES($1,$2,$3)
		ON CONFLICT DO NOTHING
	`, account.ID, account.Name, account.Email); err != nil {
		return Account{}, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT `+accountColumns+` FROM accounts WHERE LOWER(email)=LOWER($1)
	`, email).Scan(account.scanDest()...); err != nil {
		return Account{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO magic_link_tokens(token_hash,account_id,expires_at) VALUES($1,$2,$3)
	`, tokenHash, account.ID, expiresAt); err != nil {
		return Account{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Account{}, err
	}
	return account, nil
}

// ConsumeMagicLink proves the email and starts a session. If the account was
// unverified, earlier sign-in methods (set by someone who never proved the
// email) are removed and all existing sessions revoked first.
func (s *Store) ConsumeMagicLink(ctx context.Context, tokenHash, sessionHash string, expiresAt time.Time) (account Account, credentialsReset bool, err error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Account{}, false, err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `
		UPDATE magic_link_tokens
		SET consumed_at=NOW()
		WHERE token_hash=$1 AND consumed_at IS NULL AND expires_at>NOW()
		RETURNING account_id
	`, tokenHash).Scan(&account.ID)
	if err != nil {
		return Account{}, false, err
	}
	var wasVerified bool
	if err := tx.QueryRow(ctx, `
		SELECT email_verified_at IS NOT NULL,
			password_hash IS NOT NULL OR EXISTS(SELECT 1 FROM passkeys WHERE account_id=accounts.id)
		FROM accounts WHERE id=$1 FOR UPDATE
	`, account.ID).Scan(&wasVerified, &credentialsReset); err != nil {
		return Account{}, false, err
	}
	if !wasVerified {
		if _, err := tx.Exec(ctx, `UPDATE accounts SET email_verified_at=NOW(), password_hash=NULL WHERE id=$1`, account.ID); err != nil {
			return Account{}, false, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM passkeys WHERE account_id=$1`, account.ID); err != nil {
			return Account{}, false, err
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=NOW() WHERE account_id=$1 AND revoked_at IS NULL`, account.ID); err != nil {
			return Account{}, false, err
		}
	}
	credentialsReset = credentialsReset && !wasVerified
	if err := tx.QueryRow(ctx, `SELECT `+accountColumns+` FROM accounts WHERE id=$1`, account.ID).Scan(account.scanDest()...); err != nil {
		return Account{}, false, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)
	`, sessionHash, account.ID, expiresAt); err != nil {
		return Account{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Account{}, false, err
	}
	return account, credentialsReset, nil
}

func (s *Store) AccountForSession(ctx context.Context, tokenHash string) (Account, error) {
	var account Account
	err := s.Pool.QueryRow(ctx, `
		SELECT a.id,a.name,a.email,a.email_verified_at IS NOT NULL,a.password_hash IS NOT NULL
		FROM sessions s JOIN accounts a ON a.id=s.account_id
		WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>NOW()
	`, tokenHash).Scan(account.scanDest()...)
	return account, err
}

// CreateAccountWithPassword creates an unverified account and its first session.
func (s *Store) CreateAccountWithPassword(ctx context.Context, id, name, email, passwordHash, sessionHash string, sessionExpires time.Time) (Account, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		INSERT INTO accounts(id,name,email,password_hash) VALUES($1,$2,$3,$4)
		ON CONFLICT DO NOTHING
	`, id, name, email, passwordHash)
	if err != nil {
		return Account{}, err
	}
	if tag.RowsAffected() == 0 {
		return Account{}, ErrEmailTaken
	}
	if _, err := tx.Exec(ctx, `INSERT INTO sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)`, sessionHash, id, sessionExpires); err != nil {
		return Account{}, err
	}
	account := Account{ID: id, Name: name, Email: email, HasPassword: true}
	return account, tx.Commit(ctx)
}

// AccountWithPasswordHash looks an account up by normalized email for login.
func (s *Store) AccountWithPasswordHash(ctx context.Context, email string) (Account, string, error) {
	var account Account
	var hash *string
	err := s.Pool.QueryRow(ctx, `
		SELECT `+accountColumns+`,password_hash FROM accounts WHERE LOWER(email)=LOWER($1)
	`, email).Scan(append(account.scanDest(), &hash)...)
	if hash == nil {
		return account, "", err
	}
	return account, *hash, err
}

func (s *Store) PasswordHash(ctx context.Context, accountID string) (string, error) {
	var hash *string
	err := s.Pool.QueryRow(ctx, `SELECT password_hash FROM accounts WHERE id=$1`, accountID).Scan(&hash)
	if hash == nil {
		return "", err
	}
	return *hash, err
}

func (s *Store) CreateSession(ctx context.Context, accountID, tokenHash string, expiresAt time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)`, tokenHash, accountID, expiresAt)
	return err
}

// SetPassword stores a new hash. With keepSessionHash set, every other session is revoked.
func (s *Store) SetPassword(ctx context.Context, accountID, passwordHash, keepSessionHash string) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE accounts SET password_hash=$2 WHERE id=$1`, accountID, passwordHash); err != nil {
		return err
	}
	if keepSessionHash != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE sessions SET revoked_at=NOW()
			WHERE account_id=$1 AND token_hash<>$2 AND revoked_at IS NULL
		`, accountID, keepSessionHash); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) RevokeSession(ctx context.Context, tokenHash string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE sessions SET revoked_at=NOW()
		WHERE token_hash=$1 AND revoked_at IS NULL
	`, tokenHash)
	return err
}

func (s *Store) GetAccount(ctx context.Context, memberID string) (Account, error) {
	var account Account
	err := s.Pool.QueryRow(ctx, `
		SELECT `+accountColumns+` FROM accounts WHERE id=$1
	`, memberID).Scan(account.scanDest()...)
	return account, err
}

type Passkey struct {
	ID         string     `json:"id"` // base64url credential ID
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// CreateAccountWithPasskey creates an unverified account, its first passkey and a session.
func (s *Store) CreateAccountWithPasskey(ctx context.Context, id, name, email, passkeyName string, credential webauthn.Credential, sessionHash string, sessionExpires time.Time) (Account, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `INSERT INTO accounts(id,name,email) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, id, name, email)
	if err != nil {
		return Account{}, err
	}
	if tag.RowsAffected() == 0 {
		return Account{}, ErrEmailTaken
	}
	if err := insertPasskey(ctx, tx, id, passkeyName, credential); err != nil {
		return Account{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO sessions(token_hash,account_id,expires_at) VALUES($1,$2,$3)`, sessionHash, id, sessionExpires); err != nil {
		return Account{}, err
	}
	return Account{ID: id, Name: name, Email: email}, tx.Commit(ctx)
}

func insertPasskey(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, accountID, name string, credential webauthn.Credential) error {
	raw, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO passkeys(id,account_id,name,credential) VALUES($1,$2,$3,$4)`, credential.ID, accountID, name, raw)
	return err
}

func (s *Store) AddPasskey(ctx context.Context, accountID, name string, credential webauthn.Credential) error {
	return insertPasskey(ctx, s.Pool, accountID, name, credential)
}

func (s *Store) PasskeyCredentials(ctx context.Context, accountID string) ([]webauthn.Credential, error) {
	rows, err := s.Pool.Query(ctx, `SELECT credential FROM passkeys WHERE account_id=$1 ORDER BY created_at`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var credentials []webauthn.Credential
	for rows.Next() {
		var raw []byte
		var credential webauthn.Credential
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &credential); err != nil {
			return nil, err
		}
		credentials = append(credentials, credential)
	}
	return credentials, rows.Err()
}

func (s *Store) ListPasskeys(ctx context.Context, accountID string) ([]Passkey, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,name,created_at,last_used_at FROM passkeys WHERE account_id=$1 ORDER BY created_at`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	passkeys := []Passkey{}
	for rows.Next() {
		var raw []byte
		var passkey Passkey
		if err := rows.Scan(&raw, &passkey.Name, &passkey.CreatedAt, &passkey.LastUsedAt); err != nil {
			return nil, err
		}
		passkey.ID = base64.RawURLEncoding.EncodeToString(raw)
		passkeys = append(passkeys, passkey)
	}
	return passkeys, rows.Err()
}

// TouchPasskey saves the updated credential (sign count) and last-used time after a login.
func (s *Store) TouchPasskey(ctx context.Context, credential webauthn.Credential) error {
	raw, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `UPDATE passkeys SET credential=$2, last_used_at=NOW() WHERE id=$1`, credential.ID, raw)
	return err
}

func (s *Store) DeletePasskey(ctx context.Context, accountID, encodedID string) (bool, error) {
	id, err := base64.RawURLEncoding.DecodeString(encodedID)
	if err != nil {
		return false, nil
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM passkeys WHERE id=$1 AND account_id=$2`, id, accountID)
	return tag.RowsAffected() > 0, err
}

func (s *Store) Close() {
	s.Pool.Close()
}
