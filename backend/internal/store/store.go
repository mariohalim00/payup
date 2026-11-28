package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool *pgxpool.Pool
}

type Member struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

type Group struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Currency string   `json:"currency"`
	OwnerID  string   `json:"ownerId"`
	Closed   bool     `json:"closed"`
	Members  []Member `json:"members"`
}

type Payer struct {
	MemberID   string `json:"memberId"`
	MinorUnits int64  `json:"minorUnits"`
}

type Expense struct {
	ID          string  `json:"id"`
	Description string  `json:"description"`
	AmountMinor int64   `json:"amountMinor"`
	Currency    string  `json:"currency"`
	ExpenseDate string  `json:"expenseDate"`
	Payers      []Payer `json:"payers"`
	Shares      []Share `json:"shares"`
}

type Share struct {
	MemberID   string `json:"memberId"`
	MinorUnits int64  `json:"minorUnits"`
}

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

func (s *Store) CreateGroup(ctx context.Context, id, name, currency, ownerID, ownerName string, memberNames []string) (Group, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Group{}, err
	}
	defer tx.Rollback(ctx)

	if strings.TrimSpace(ownerName) == "" {
		return Group{}, fmt.Errorf("owner name is required")
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if len(currency) != 3 {
		return Group{}, fmt.Errorf("currency must be a 3-letter ISO code")
	}

	if _, err := tx.Exec(ctx, `INSERT INTO members(id, name) VALUES ($1,$2)`, ownerID, strings.TrimSpace(ownerName)); err != nil {
		return Group{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO groups(id,name,currency,owner_id) VALUES ($1,$2,$3,$4)`,
		id, strings.TrimSpace(name), currency, ownerID,
	); err != nil {
		return Group{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO group_members(group_id,member_id,role) VALUES ($1,$2,'owner')`,
		id, ownerID,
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
		if _, err := tx.Exec(ctx, `INSERT INTO members(id,name) VALUES($1,$2)`, memberID, name); err != nil {
			return Group{}, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO group_members(group_id,member_id,role) VALUES($1,$2,'member')`,
			id, memberID,
		); err != nil {
			return Group{}, err
		}
		members = append(members, Member{ID: memberID, Name: name, Role: "member"})
	}

	if err := tx.Commit(ctx); err != nil {
		return Group{}, err
	}
	return Group{ID: id, Name: strings.TrimSpace(name), Currency: currency, OwnerID: ownerID, Members: members}, nil
}

func (s *Store) ListGroups(ctx context.Context) ([]Group, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT g.id,g.name,g.currency,g.owner_id,g.closed
		FROM groups g
		ORDER BY g.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := make([]Group, 0)
	for rows.Next() {
		var group Group
		if err := rows.Scan(&group.ID, &group.Name, &group.Currency, &group.OwnerID, &group.Closed); err != nil {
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

func (s *Store) membersForGroup(ctx context.Context, groupID string) ([]Member, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT m.id,m.name,gm.role
		FROM group_members gm
		JOIN members m ON m.id = gm.member_id
		WHERE gm.group_id=$1 AND gm.active=TRUE
		ORDER BY gm.role='owner' DESC,m.name
	`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := make([]Member, 0)
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.ID, &member.Name, &member.Role); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (s *Store) CreateExpense(ctx context.Context, expenseID, groupID, description, expenseDate, createdBy string, amountMinor int64, payers []Payer, participantIDs []string) (Expense, error) {
	if amountMinor <= 0 {
		return Expense{}, fmt.Errorf("amount must be positive")
	}
	if len(payers) == 0 || len(participantIDs) == 0 {
		return Expense{}, fmt.Errorf("payers and participants are required")
	}

	var payerTotal int64
	for _, payer := range payers {
		payerTotal += payer.MinorUnits
	}
	if payerTotal != amountMinor {
		return Expense{}, fmt.Errorf("payer contributions must total the expense")
	}

	currency, err := s.groupCurrency(ctx, groupID)
	if err != nil {
		return Expense{}, err
	}
	if createdBy == "" {
		err := s.Pool.QueryRow(ctx, `SELECT owner_id FROM groups WHERE id=$1`, groupID).Scan(&createdBy)
		if err != nil {
			return Expense{}, err
		}
	}

	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Expense{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`INSERT INTO expenses(id,group_id,description,amount_minor,currency,expense_date,created_by)
		 VALUES($1,$2,$3,$4,$5,$6,$7)`,
		expenseID, groupID, strings.TrimSpace(description), amountMinor, currency, expenseDate, createdBy,
	); err != nil {
		return Expense{}, err
	}
	for _, payer := range payers {
		if _, err := tx.Exec(ctx,
			`INSERT INTO expense_payers(expense_id,member_id,minor_units) VALUES($1,$2,$3)`,
			expenseID, payer.MemberID, payer.MinorUnits,
		); err != nil {
			return Expense{}, err
		}
	}

	base := amountMinor / int64(len(participantIDs))
	remainder := amountMinor % int64(len(participantIDs))
	shares := make([]Share, len(participantIDs))
	for i, memberID := range participantIDs {
		shareAmount := base
		if int64(i) < remainder {
			shareAmount++
		}
		shares[i] = Share{MemberID: memberID, MinorUnits: shareAmount}
		if _, err := tx.Exec(ctx,
			`INSERT INTO expense_shares(expense_id,member_id,minor_units) VALUES($1,$2,$3)`,
			expenseID, memberID, shareAmount,
		); err != nil {
			return Expense{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Expense{}, err
	}
	return Expense{
		ID: expenseID, Description: strings.TrimSpace(description), AmountMinor: amountMinor,
		Currency: currency, ExpenseDate: expenseDate, Payers: payers, Shares: shares,
	}, nil
}

func (s *Store) groupCurrency(ctx context.Context, groupID string) (string, error) {
	var currency string
	err := s.Pool.QueryRow(ctx, `SELECT currency FROM groups WHERE id=$1`, groupID).Scan(&currency)
	return currency, err
}

func (s *Store) ListExpenses(ctx context.Context, groupID string) ([]Expense, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id,description,amount_minor,currency,expense_date::text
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
		if err := rows.Scan(&expense.ID, &expense.Description, &expense.AmountMinor, &expense.Currency, &expense.ExpenseDate); err != nil {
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

func (s *Store) CreateSettlement(ctx context.Context, id, groupID, fromMemberID, toMemberID string, minorUnits int64) error {
	if minorUnits <= 0 {
		return fmt.Errorf("settlement amount must be positive")
	}
	currency, err := s.groupCurrency(ctx, groupID)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO settlements(id,group_id,from_member_id,to_member_id,minor_units,currency)
		VALUES($1,$2,$3,$4,$5,$6)
	`, id, groupID, fromMemberID, toMemberID, minorUnits, currency)
	return err
}

func (s *Store) Close() {
	s.Pool.Close()
}
