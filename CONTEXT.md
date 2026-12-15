# Context

## Shared Expense Group

A shared expense group is a collection of people tracking and settling expenses together. A trip is a time-bounded shared expense group, but the domain also allows non-trip groups such.

## Account

An account is a person's authenticated identity in the application.

## Email Verification

Email verification is proof that an account's holder controls its email address, given by consuming an emailed sign-in link. A password or passkey sign-up starts unverified; verifying an unverified account removes its earlier sign-in methods.

## Sign-in Method

A sign-in method is a way an account proves its identity: an emailed link, a password, or a passkey. Removing the last password or passkey is allowed because the emailed link remains.

## Passkey

A passkey is a device-held credential an account uses to sign in without typing an email or password. An account may have several.

## Member

A member is a person's participation in a particular shared expense group. The same account may be a member of multiple groups.

## Placeholder Member

A placeholder member is a group participant without an account. An organizer may assign expenses and shares to it until the person registers or claims it.

## Expense

An expense is a spending event recorded in a shared expense group.

## Payer

A payer is a member who contributed funds toward an expense. An expense may have multiple payers.

## Split

A split defines how an expense is allocated among participating members.

## Settlement

A settlement is an explicit transfer of money between members that reduces balances.

## Reimbursement Plan

A reimbursement plan is a computed set of suggested settlements that reduces or eliminates a shared expense group's balances. It is advisory until members record settlements.

## Shared Expense Group Owner

A shared expense group owner is the member with ultimate authority over the group. A group has exactly one owner.

## Shared Expense Group Admin

A shared expense group admin is a member authorized to manage group settings and membership.

## Group Invitation

A group invitation is an acceptance record that may grant access and membership to a person or account.

## Payer Contribution

A payer contribution is the amount a member funds toward an expense. Payer contributions and split shares are independent.

## Item Share

An item share is the allocation of an expense item among members.

## Extra Charge

An extra charge is an amount attached to an expense or receipt, such as tax, tip, discount, service charge, or delivery fee.

## Active Member

An active member is a member who may participate in a shared expense group. An inactive member retains historical allocations but does not receive new allocations.

## Closed Shared Expense Group

A closed shared expense group has frozen balances and no normal expense or settlement changes until reopened.

## Archived Shared Expense Group

An archived shared expense group is a closed group retained as non-editable history.

## Receipt Draft

A receipt draft is an OCR-produced expense proposal that is not recorded until a member confirms it.

## Expense Category

An expense category is an optional classification used for reporting. It does not change how an expense is split.

## Refund

A refund is a linked, negative cash flow that offsets or reverses part of an expense and follows the expense split.

## Comment

A comment is a member-authored note attached to a domain item such as an expense or settlement.
