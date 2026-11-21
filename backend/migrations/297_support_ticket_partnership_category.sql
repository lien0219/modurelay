ALTER TABLE support_tickets
    DROP CONSTRAINT IF EXISTS support_tickets_category_check;

ALTER TABLE support_tickets
    ADD CONSTRAINT support_tickets_category_check
    CHECK (category IN ('technical', 'billing', 'account', 'other', 'partnership'));
