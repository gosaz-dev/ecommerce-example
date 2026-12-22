package b2b

import "github.com/gosaz-dev/gosaz/schema"

// CompanyAccount represents a B2B organization with credit terms and contract pricing.
type CompanyAccount struct {
	CompanyAccountGenerated
}

func (CompanyAccount) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(160)),
		schema.StringField("slug", schema.Required(), schema.Unique(), schema.MaxLength(160)),
		schema.StringField("tax_id", schema.Optional(), schema.MaxLength(64)),
		schema.EmailField("billing_email", schema.Required(), schema.MaxLength(254)),
		schema.StringField("payment_terms", schema.Default("net_30"), schema.MaxLength(20), schema.ChoicesFromPairsOpts("prepaid", "Prepaid", "net_15", "Net 15", "net_30", "Net 30", "net_60", "Net 60")),
		schema.StringField("status", schema.Default("pending_review"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("pending_review", "Pending Review", "approved", "Approved", "suspended", "Suspended")),
		schema.Int64Field("credit_limit_cents", schema.Default(500000), schema.DBComment("Maximum open B2B credit balance in minor units")),
		schema.Int64Field("credit_used_cents", schema.Default(0), schema.OperationOnly(), schema.DBComment("Current open credit exposure in minor units")),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.JSONField("metadata", schema.Default("{}"), schema.DBComment("Procurement portal settings and ERP identifiers")),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (CompanyAccount) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "company_accounts",
		TableComment:        "Enterprise B2B customer organizations with credit limits and payment terms",
		API:                 true,
		OrderBy:             []string{"name"},
		OperationOnlyFields: []string{"status", "credit_used_cents"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_company_accounts_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('pending_review', 'approved', 'suspended')",
			},
			{
				Name:      "chk_company_accounts_terms",
				Type:      schema.ConstraintTypeCheck,
				Condition: "payment_terms IN ('prepaid', 'net_15', 'net_30', 'net_60')",
			},
			{
				Name:      "chk_company_accounts_credit",
				Type:      schema.ConstraintTypeCheck,
				Condition: "credit_limit_cents >= 0 AND credit_used_cents >= 0 AND credit_used_cents <= credit_limit_cents",
			},
		},
	}
}

// CompanyMember associates a user with a B2B organization and spending authority.
type CompanyMember struct {
	CompanyMemberGenerated
}

func (CompanyMember) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("company_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("user_id", schema.Required(), schema.DBIndex()),
		schema.StringField("role", schema.Default("buyer"), schema.MaxLength(24), schema.ChoicesFromPairsOpts("buyer", "Buyer", "approver", "Approver", "admin", "Company Admin")),
		schema.Int64Field("spending_limit_cents", schema.Optional(), schema.DBComment("Optional per-order approval threshold")),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (CompanyMember) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("company_id", "CompanyAccount",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("members"),
		),
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("company_memberships"),
		),
	}
}

func (CompanyMember) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "company_members",
		TableComment:   "Users authorized to purchase on behalf of a B2B company account",
		API:            true,
		UniqueTogether: [][]string{{"company_id", "user_id"}},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_company_members_role",
				Type:      schema.ConstraintTypeCheck,
				Condition: "role IN ('buyer', 'approver', 'admin')",
			},
		},
	}
}

// PriceList defines negotiated contract or customer-tier pricing overrides.
type PriceList struct {
	PriceListGenerated
}

func (PriceList) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("code", schema.Required(), schema.Unique(), schema.MaxLength(40)),
		schema.StringField("name", schema.Required(), schema.MaxLength(140)),
		schema.Int64Field("company_id", schema.Optional(), schema.DBIndex()),
		schema.StringField("customer_tier", schema.Optional(), schema.MaxLength(20), schema.ChoicesFromPairsOpts("standard", "Standard", "silver", "Silver", "gold", "Gold", "vip", "VIP")),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.Int32Field("priority", schema.Default(100), schema.DBComment("Lower priority takes precedence")),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("starts_at", schema.Optional()),
		schema.DateTimeField("ends_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (PriceList) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("company_id", "CompanyAccount",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("price_lists"),
		),
	}
}

func (PriceList) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "price_lists",
		TableComment: "Negotiated B2B contract and loyalty-tier price lists",
		API:          true,
		OrderBy:      []string{"priority", "code"},
	}
}

// PriceListEntry sets a volume-tiered unit price for a SKU inside a PriceList.
type PriceListEntry struct {
	PriceListEntryGenerated
}

func (PriceListEntry) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("price_list_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("variant_id", schema.Required(), schema.DBIndex()),
		schema.Int32Field("min_quantity", schema.Default(1)),
		schema.Int64Field("unit_price_cents", schema.Required()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (PriceListEntry) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("price_list_id", "PriceList",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("entries"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("price_list_entries"),
		),
	}
}

func (PriceListEntry) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "price_list_entries",
		TableComment:   "Volume-tiered SKU unit prices for a price list",
		API:            true,
		UniqueTogether: [][]string{{"price_list_id", "variant_id", "min_quantity"}},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_price_list_entries_bounds",
				Type:      schema.ConstraintTypeCheck,
				Condition: "min_quantity >= 1 AND unit_price_cents >= 0",
			},
		},
	}
}

// QuoteRequest captures a B2B Request-for-Quote (RFQ) that can be approved and converted into an Order.
type QuoteRequest struct {
	QuoteRequestGenerated
}

func (QuoteRequest) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("quote_number", schema.Required(), schema.Unique(), schema.MaxLength(32), schema.Editable(false)),
		schema.Int64Field("company_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("requested_by_id", schema.Required(), schema.DBIndex()),
		schema.StringField("status", schema.Default("submitted"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("draft", "Draft", "submitted", "Submitted", "approved", "Approved", "converted", "Converted", "rejected", "Rejected", "expired", "Expired")),
		schema.JSONField("requested_items", schema.Required(), schema.DBComment("JSON array of requested SKU/variant quantities and target prices")),
		schema.Int64Field("quoted_total_cents", schema.Default(0), schema.OperationOnly()),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.TextField("notes", schema.Optional()),
		schema.DateTimeField("expires_at", schema.Optional()),
		schema.Int64Field("converted_order_id", schema.Optional(), schema.OperationOnly()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (QuoteRequest) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("company_id", "CompanyAccount",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("quotes"),
		),
		schema.ForeignKeyField("requested_by_id", "User",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("quote_requests"),
		),
		schema.ForeignKeyField("converted_order_id", "Order",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("source_quotes"),
		),
	}
}

func (QuoteRequest) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "quote_requests",
		TableComment:        "Enterprise B2B Requests for Quote (RFQs) with approval and order conversion workflow",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"status", "quoted_total_cents", "converted_order_id"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_quote_requests_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('draft', 'submitted', 'approved', 'converted', 'rejected', 'expired')",
			},
			{
				Name:      "chk_quote_requests_total",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quoted_total_cents >= 0",
			},
		},
	}
}
