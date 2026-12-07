-- 0025 down: recreates the Profit Analytics tables (structure only, generated with pg_dump -s).
-- PostgreSQL database dump






-- Name: advertising_costs; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.advertising_costs (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    sales_channel_id uuid NOT NULL,
    channel_account_id uuid,
    variant_id uuid,
    campaign_name character varying(200) NOT NULL,
    spend_date date NOT NULL,
    ad_spend numeric(16,2) NOT NULL,
    attributed_orders integer DEFAULT 0 NOT NULL,
    source character varying(20) DEFAULT 'MANUAL'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    seller_store_id uuid,
    CONSTRAINT advertising_costs_ad_spend_check CHECK ((ad_spend >= (0)::numeric)),
    CONSTRAINT advertising_costs_attributed_orders_check CHECK ((attributed_orders >= 0)),
    CONSTRAINT advertising_costs_source_check CHECK (((source)::text = ANY ((ARRAY['API'::character varying, 'MANUAL'::character varying, 'IMPORT'::character varying])::text[])))
);


-- Name: business_expenses; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.business_expenses (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    category_code character varying(40) NOT NULL,
    expense_date date NOT NULL,
    amount numeric(16,2) NOT NULL,
    allocation_method character varying(30) DEFAULT 'DIRECT'::character varying NOT NULL,
    related_order_id uuid,
    related_variant_id uuid,
    sales_channel_id uuid,
    channel_account_id uuid,
    attachment_name character varying(255),
    notes character varying(500),
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    seller_store_id uuid,
    CONSTRAINT business_expenses_allocation_method_check CHECK (((allocation_method)::text = ANY ((ARRAY['DIRECT'::character varying, 'NET_SALES_RATIO'::character varying, 'ORDER_COUNT'::character varying])::text[]))),
    CONSTRAINT business_expenses_amount_check CHECK ((amount >= (0)::numeric)),
    CONSTRAINT business_expenses_category_code_check CHECK (((category_code)::text = ANY ((ARRAY['ADVERTISING'::character varying, 'PACKAGING'::character varying, 'SHIPPING'::character varying, 'OPERATIONAL'::character varying, 'RETURN_HANDLING'::character varying, 'OTHER'::character varying])::text[])))
);


-- Name: expense_categories; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.expense_categories (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    code character varying(40) NOT NULL,
    name character varying(100) NOT NULL,
    is_direct boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT expense_categories_code_check CHECK (((code)::text = ANY ((ARRAY['ADVERTISING'::character varying, 'PACKAGING'::character varying, 'SHIPPING'::character varying, 'OPERATIONAL'::character varying, 'RETURN_HANDLING'::character varying, 'OTHER'::character varying])::text[])))
);


-- Name: product_cost_history; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.product_cost_history (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    product_id uuid,
    variant_id uuid NOT NULL,
    purchase_order_id uuid,
    ledger_entry_id uuid,
    costing_method character varying(20) NOT NULL,
    quantity integer NOT NULL,
    unit_cost numeric(15,2) NOT NULL,
    effective_from timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT product_cost_history_costing_method_check CHECK (((costing_method)::text = ANY ((ARRAY['WAC'::character varying, 'FIFO'::character varying])::text[]))),
    CONSTRAINT product_cost_history_quantity_check CHECK ((quantity > 0)),
    CONSTRAINT product_cost_history_unit_cost_check CHECK ((unit_cost >= (0)::numeric))
);


-- Name: profit_calculation_logs; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.profit_calculation_logs (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    profit_transaction_id uuid,
    trigger_source character varying(40) NOT NULL,
    formula_version character varying(20) DEFAULT 'v1.0'::character varying NOT NULL,
    verification_before character varying(20),
    verification_after character varying(20) NOT NULL,
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


-- Name: profit_cost_breakdowns; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.profit_cost_breakdowns (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    profit_transaction_id uuid NOT NULL,
    cost_group character varying(40) NOT NULL,
    component_code character varying(60) NOT NULL,
    amount numeric(15,2) NOT NULL,
    is_estimated boolean DEFAULT false NOT NULL,
    source_reference character varying(120),
    CONSTRAINT profit_cost_breakdowns_amount_check CHECK ((amount >= (0)::numeric)),
    CONSTRAINT profit_cost_breakdowns_cost_group_check CHECK (((cost_group)::text = ANY ((ARRAY['COGS'::character varying, 'MARKETPLACE_FEE'::character varying, 'ADVERTISING'::character varying, 'SHIPPING'::character varying, 'PACKAGING'::character varying, 'RETURN_HANDLING'::character varying, 'OVERHEAD_ALLOCATION'::character varying, 'OTHER'::character varying])::text[])))
);


-- Name: profit_sync_jobs; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.profit_sync_jobs (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    sales_channel_id uuid NOT NULL,
    channel_account_id uuid,
    job_type character varying(40) NOT NULL,
    range_from timestamp with time zone NOT NULL,
    range_to timestamp with time zone NOT NULL,
    status character varying(25) DEFAULT 'PENDING'::character varying NOT NULL,
    idempotency_key character varying(200) NOT NULL,
    orders_fetched integer DEFAULT 0 NOT NULL,
    escrows_confirmed integer DEFAULT 0 NOT NULL,
    attempt_count integer DEFAULT 0 NOT NULL,
    max_attempts integer DEFAULT 5 NOT NULL,
    next_attempt_at timestamp with time zone,
    error_summary character varying(500),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    finished_at timestamp with time zone,
    CONSTRAINT profit_sync_jobs_job_type_check CHECK (((job_type)::text = ANY ((ARRAY['ORDER_SYNC'::character varying, 'ESCROW_SYNC'::character varying, 'INCOME_STATEMENT_SYNC'::character varying, 'HISTORICAL_IMPORT'::character varying])::text[]))),
    CONSTRAINT profit_sync_jobs_status_check CHECK (((status)::text = ANY ((ARRAY['PENDING'::character varying, 'RUNNING'::character varying, 'SUCCEEDED'::character varying, 'PARTIALLY_FAILED'::character varying, 'FAILED'::character varying])::text[])))
);


-- Name: profit_transaction_items; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.profit_transaction_items (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    profit_transaction_id uuid NOT NULL,
    order_item_id uuid NOT NULL,
    product_id uuid,
    variant_id uuid,
    sku character varying(100) NOT NULL,
    quantity_sold integer NOT NULL,
    unit_selling_price numeric(15,2) NOT NULL,
    seller_discount numeric(15,2) DEFAULT 0 NOT NULL,
    historical_unit_cost numeric(15,2) NOT NULL,
    line_cogs numeric(16,2) NOT NULL,
    line_gross_profit numeric(16,2) NOT NULL,
    CONSTRAINT profit_transaction_items_historical_unit_cost_check CHECK ((historical_unit_cost >= (0)::numeric)),
    CONSTRAINT profit_transaction_items_line_cogs_check CHECK ((line_cogs >= (0)::numeric)),
    CONSTRAINT profit_transaction_items_quantity_sold_check CHECK ((quantity_sold > 0)),
    CONSTRAINT profit_transaction_items_seller_discount_check CHECK ((seller_discount >= (0)::numeric)),
    CONSTRAINT profit_transaction_items_unit_selling_price_check CHECK ((unit_selling_price >= (0)::numeric))
);


-- Name: profit_transactions; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.profit_transactions (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    order_id uuid NOT NULL,
    sales_channel_id uuid NOT NULL,
    channel_account_id uuid,
    return_id uuid,
    costing_method character varying(20) NOT NULL,
    gross_sales numeric(16,2) NOT NULL,
    seller_discounts numeric(16,2) DEFAULT 0 NOT NULL,
    seller_funded_refunds numeric(16,2) DEFAULT 0 NOT NULL,
    net_sales numeric(16,2) NOT NULL,
    total_cogs numeric(16,2) DEFAULT 0 NOT NULL,
    gross_profit numeric(16,2) NOT NULL,
    marketplace_fees numeric(16,2) DEFAULT 0 NOT NULL,
    advertising_cost numeric(16,2) DEFAULT 0 NOT NULL,
    shipping_expenses numeric(16,2) DEFAULT 0 NOT NULL,
    direct_other_expenses numeric(16,2) DEFAULT 0 NOT NULL,
    contribution_profit numeric(16,2) NOT NULL,
    allocated_overhead numeric(16,2) DEFAULT 0 NOT NULL,
    net_profit numeric(16,2) NOT NULL,
    net_profit_margin_pct numeric(8,2) DEFAULT 0 NOT NULL,
    escrow_amount numeric(16,2),
    actual_payout_amount numeric(16,2),
    verification_status character varying(20) DEFAULT 'ESTIMATED'::character varying NOT NULL,
    reconciliation_status character varying(20) DEFAULT 'PENDING'::character varying NOT NULL,
    calculated_at timestamp with time zone DEFAULT now() NOT NULL,
    seller_store_id uuid,
    CONSTRAINT profit_transactions_advertising_cost_check CHECK ((advertising_cost >= (0)::numeric)),
    CONSTRAINT profit_transactions_allocated_overhead_check CHECK ((allocated_overhead >= (0)::numeric)),
    CONSTRAINT profit_transactions_costing_method_check CHECK (((costing_method)::text = ANY ((ARRAY['WAC'::character varying, 'FIFO'::character varying])::text[]))),
    CONSTRAINT profit_transactions_direct_other_expenses_check CHECK ((direct_other_expenses >= (0)::numeric)),
    CONSTRAINT profit_transactions_gross_sales_check CHECK ((gross_sales >= (0)::numeric)),
    CONSTRAINT profit_transactions_marketplace_fees_check CHECK ((marketplace_fees >= (0)::numeric)),
    CONSTRAINT profit_transactions_reconciliation_status_check CHECK (((reconciliation_status)::text = ANY ((ARRAY['PENDING'::character varying, 'MATCHED'::character varying, 'DISCREPANCY'::character varying])::text[]))),
    CONSTRAINT profit_transactions_seller_discounts_check CHECK ((seller_discounts >= (0)::numeric)),
    CONSTRAINT profit_transactions_seller_funded_refunds_check CHECK ((seller_funded_refunds >= (0)::numeric)),
    CONSTRAINT profit_transactions_shipping_expenses_check CHECK ((shipping_expenses >= (0)::numeric)),
    CONSTRAINT profit_transactions_total_cogs_check CHECK ((total_cogs >= (0)::numeric)),
    CONSTRAINT profit_transactions_verification_status_check CHECK (((verification_status)::text = ANY ((ARRAY['INCOMPLETE'::character varying, 'ESTIMATED'::character varying, 'CONFIRMED'::character varying])::text[])))
);


-- Name: returns; Type: TABLE; Schema: public; Owner: -

CREATE TABLE public.returns (
    id uuid NOT NULL,
    merchant_id uuid NOT NULL,
    order_id uuid NOT NULL,
    return_sn character varying(120) NOT NULL,
    seller_funded_refund numeric(15,2) DEFAULT 0 NOT NULL,
    platform_funded_refund numeric(15,2) DEFAULT 0 NOT NULL,
    return_handling_cost numeric(15,2) DEFAULT 0 NOT NULL,
    status character varying(30) DEFAULT 'ACCEPTED'::character varying NOT NULL,
    occurred_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT returns_platform_funded_refund_check CHECK ((platform_funded_refund >= (0)::numeric)),
    CONSTRAINT returns_return_handling_cost_check CHECK ((return_handling_cost >= (0)::numeric)),
    CONSTRAINT returns_seller_funded_refund_check CHECK ((seller_funded_refund >= (0)::numeric)),
    CONSTRAINT returns_status_check CHECK (((status)::text = ANY ((ARRAY['REQUESTED'::character varying, 'ACCEPTED'::character varying, 'DISPUTED'::character varying, 'CANCELLED'::character varying])::text[])))
);


-- Name: advertising_costs advertising_costs_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.advertising_costs
    ADD CONSTRAINT advertising_costs_pkey PRIMARY KEY (id);


-- Name: business_expenses business_expenses_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_pkey PRIMARY KEY (id);


-- Name: business_expenses business_expenses_tenant_uq; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_tenant_uq UNIQUE (id, merchant_id);


-- Name: expense_categories expense_categories_code_uq; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.expense_categories
    ADD CONSTRAINT expense_categories_code_uq UNIQUE (merchant_id, code);


-- Name: expense_categories expense_categories_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.expense_categories
    ADD CONSTRAINT expense_categories_pkey PRIMARY KEY (id);


-- Name: expense_categories expense_categories_tenant_uq; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.expense_categories
    ADD CONSTRAINT expense_categories_tenant_uq UNIQUE (id, merchant_id);


-- Name: product_cost_history product_cost_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.product_cost_history
    ADD CONSTRAINT product_cost_history_pkey PRIMARY KEY (id);


-- Name: profit_calculation_logs profit_calculation_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_calculation_logs
    ADD CONSTRAINT profit_calculation_logs_pkey PRIMARY KEY (id);


-- Name: profit_cost_breakdowns profit_cost_breakdowns_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_cost_breakdowns
    ADD CONSTRAINT profit_cost_breakdowns_pkey PRIMARY KEY (id);


-- Name: profit_sync_jobs profit_sync_jobs_idem_uq; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_sync_jobs
    ADD CONSTRAINT profit_sync_jobs_idem_uq UNIQUE (merchant_id, idempotency_key);


-- Name: profit_sync_jobs profit_sync_jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_sync_jobs
    ADD CONSTRAINT profit_sync_jobs_pkey PRIMARY KEY (id);


-- Name: profit_transaction_items profit_transaction_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transaction_items
    ADD CONSTRAINT profit_transaction_items_pkey PRIMARY KEY (id);


-- Name: profit_transactions profit_transactions_order_uq; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_order_uq UNIQUE (order_id);


-- Name: profit_transactions profit_transactions_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_pkey PRIMARY KEY (id);


-- Name: profit_transactions profit_transactions_tenant_uq; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_tenant_uq UNIQUE (id, merchant_id);


-- Name: returns returns_pkey; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.returns
    ADD CONSTRAINT returns_pkey PRIMARY KEY (id);


-- Name: returns returns_sn_uq; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.returns
    ADD CONSTRAINT returns_sn_uq UNIQUE (merchant_id, return_sn);


-- Name: returns returns_tenant_uq; Type: CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.returns
    ADD CONSTRAINT returns_tenant_uq UNIQUE (id, merchant_id);


-- Name: business_expenses_date_idx; Type: INDEX; Schema: public; Owner: -

CREATE INDEX business_expenses_date_idx ON public.business_expenses USING btree (merchant_id, expense_date DESC);


-- Name: product_cost_history_lookup_idx; Type: INDEX; Schema: public; Owner: -

CREATE INDEX product_cost_history_lookup_idx ON public.product_cost_history USING btree (merchant_id, variant_id, effective_from DESC);


-- Name: profit_transactions_merchant_calc_idx; Type: INDEX; Schema: public; Owner: -

CREATE INDEX profit_transactions_merchant_calc_idx ON public.profit_transactions USING btree (merchant_id, verification_status, calculated_at DESC);


-- Name: profit_transactions_seller_store_idx; Type: INDEX; Schema: public; Owner: -

CREATE INDEX profit_transactions_seller_store_idx ON public.profit_transactions USING btree (merchant_id, seller_store_id, calculated_at DESC);


-- Name: advertising_costs advertising_costs_acc_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.advertising_costs
    ADD CONSTRAINT advertising_costs_acc_fk FOREIGN KEY (channel_account_id, merchant_id) REFERENCES public.channel_accounts(id, merchant_id) ON DELETE SET NULL;


-- Name: advertising_costs advertising_costs_merchant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.advertising_costs
    ADD CONSTRAINT advertising_costs_merchant_id_fkey FOREIGN KEY (merchant_id) REFERENCES public.merchants(id) ON DELETE CASCADE;


-- Name: advertising_costs advertising_costs_sales_channel_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.advertising_costs
    ADD CONSTRAINT advertising_costs_sales_channel_id_fkey FOREIGN KEY (sales_channel_id) REFERENCES public.sales_channels(id);


-- Name: advertising_costs advertising_costs_seller_store_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.advertising_costs
    ADD CONSTRAINT advertising_costs_seller_store_fk FOREIGN KEY (seller_store_id, merchant_id) REFERENCES public.seller_stores(id, seller_id) ON DELETE SET NULL;


-- Name: advertising_costs advertising_costs_var_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.advertising_costs
    ADD CONSTRAINT advertising_costs_var_fk FOREIGN KEY (variant_id, merchant_id) REFERENCES public.product_variants(id, merchant_id) ON DELETE SET NULL;


-- Name: business_expenses business_expenses_acc_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_acc_fk FOREIGN KEY (channel_account_id, merchant_id) REFERENCES public.channel_accounts(id, merchant_id) ON DELETE SET NULL;


-- Name: business_expenses business_expenses_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);


-- Name: business_expenses business_expenses_merchant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_merchant_id_fkey FOREIGN KEY (merchant_id) REFERENCES public.merchants(id) ON DELETE CASCADE;


-- Name: business_expenses business_expenses_order_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_order_fk FOREIGN KEY (related_order_id, merchant_id) REFERENCES public.orders(id, merchant_id) ON DELETE SET NULL;


-- Name: business_expenses business_expenses_sales_channel_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_sales_channel_id_fkey FOREIGN KEY (sales_channel_id) REFERENCES public.sales_channels(id);


-- Name: business_expenses business_expenses_seller_store_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_seller_store_fk FOREIGN KEY (seller_store_id, merchant_id) REFERENCES public.seller_stores(id, seller_id) ON DELETE SET NULL;


-- Name: business_expenses business_expenses_var_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.business_expenses
    ADD CONSTRAINT business_expenses_var_fk FOREIGN KEY (related_variant_id, merchant_id) REFERENCES public.product_variants(id, merchant_id) ON DELETE SET NULL;


-- Name: expense_categories expense_categories_merchant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.expense_categories
    ADD CONSTRAINT expense_categories_merchant_id_fkey FOREIGN KEY (merchant_id) REFERENCES public.merchants(id) ON DELETE CASCADE;


-- Name: product_cost_history product_cost_history_ledger_entry_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.product_cost_history
    ADD CONSTRAINT product_cost_history_ledger_entry_id_fkey FOREIGN KEY (ledger_entry_id) REFERENCES public.inventory_ledger(id);


-- Name: product_cost_history product_cost_history_merchant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.product_cost_history
    ADD CONSTRAINT product_cost_history_merchant_id_fkey FOREIGN KEY (merchant_id) REFERENCES public.merchants(id) ON DELETE CASCADE;


-- Name: product_cost_history product_cost_history_po_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.product_cost_history
    ADD CONSTRAINT product_cost_history_po_fk FOREIGN KEY (purchase_order_id, merchant_id) REFERENCES public.purchase_orders(id, merchant_id) ON DELETE SET NULL;


-- Name: product_cost_history product_cost_history_prod_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.product_cost_history
    ADD CONSTRAINT product_cost_history_prod_fk FOREIGN KEY (product_id, merchant_id) REFERENCES public.products(id, merchant_id) ON DELETE CASCADE;


-- Name: product_cost_history product_cost_history_var_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.product_cost_history
    ADD CONSTRAINT product_cost_history_var_fk FOREIGN KEY (variant_id, merchant_id) REFERENCES public.product_variants(id, merchant_id) ON DELETE CASCADE;


-- Name: profit_calculation_logs profit_calculation_logs_merchant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_calculation_logs
    ADD CONSTRAINT profit_calculation_logs_merchant_id_fkey FOREIGN KEY (merchant_id) REFERENCES public.merchants(id) ON DELETE CASCADE;


-- Name: profit_calculation_logs profit_calculation_logs_pt_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_calculation_logs
    ADD CONSTRAINT profit_calculation_logs_pt_fk FOREIGN KEY (profit_transaction_id, merchant_id) REFERENCES public.profit_transactions(id, merchant_id) ON DELETE CASCADE;


-- Name: profit_cost_breakdowns profit_cost_breakdowns_pt_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_cost_breakdowns
    ADD CONSTRAINT profit_cost_breakdowns_pt_fk FOREIGN KEY (profit_transaction_id, merchant_id) REFERENCES public.profit_transactions(id, merchant_id) ON DELETE CASCADE;


-- Name: profit_sync_jobs profit_sync_jobs_acc_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_sync_jobs
    ADD CONSTRAINT profit_sync_jobs_acc_fk FOREIGN KEY (channel_account_id, merchant_id) REFERENCES public.channel_accounts(id, merchant_id) ON DELETE SET NULL;


-- Name: profit_sync_jobs profit_sync_jobs_merchant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_sync_jobs
    ADD CONSTRAINT profit_sync_jobs_merchant_id_fkey FOREIGN KEY (merchant_id) REFERENCES public.merchants(id) ON DELETE CASCADE;


-- Name: profit_sync_jobs profit_sync_jobs_sales_channel_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_sync_jobs
    ADD CONSTRAINT profit_sync_jobs_sales_channel_id_fkey FOREIGN KEY (sales_channel_id) REFERENCES public.sales_channels(id);


-- Name: profit_transaction_items profit_transaction_items_oi_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transaction_items
    ADD CONSTRAINT profit_transaction_items_oi_fk FOREIGN KEY (order_item_id, merchant_id) REFERENCES public.order_items(id, merchant_id) ON DELETE CASCADE;


-- Name: profit_transaction_items profit_transaction_items_pt_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transaction_items
    ADD CONSTRAINT profit_transaction_items_pt_fk FOREIGN KEY (profit_transaction_id, merchant_id) REFERENCES public.profit_transactions(id, merchant_id) ON DELETE CASCADE;


-- Name: profit_transactions profit_transactions_acc_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_acc_fk FOREIGN KEY (channel_account_id, merchant_id) REFERENCES public.channel_accounts(id, merchant_id) ON DELETE SET NULL;


-- Name: profit_transactions profit_transactions_merchant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_merchant_id_fkey FOREIGN KEY (merchant_id) REFERENCES public.merchants(id) ON DELETE CASCADE;


-- Name: profit_transactions profit_transactions_order_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_order_fk FOREIGN KEY (order_id, merchant_id) REFERENCES public.orders(id, merchant_id) ON DELETE CASCADE;


-- Name: profit_transactions profit_transactions_ret_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_ret_fk FOREIGN KEY (return_id, merchant_id) REFERENCES public.returns(id, merchant_id) ON DELETE SET NULL;


-- Name: profit_transactions profit_transactions_sales_channel_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_sales_channel_id_fkey FOREIGN KEY (sales_channel_id) REFERENCES public.sales_channels(id);


-- Name: profit_transactions profit_transactions_seller_store_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.profit_transactions
    ADD CONSTRAINT profit_transactions_seller_store_fk FOREIGN KEY (seller_store_id, merchant_id) REFERENCES public.seller_stores(id, seller_id) ON DELETE SET NULL;


-- Name: returns returns_merchant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.returns
    ADD CONSTRAINT returns_merchant_id_fkey FOREIGN KEY (merchant_id) REFERENCES public.merchants(id) ON DELETE CASCADE;


-- Name: returns returns_order_fk; Type: FK CONSTRAINT; Schema: public; Owner: -

ALTER TABLE ONLY public.returns
    ADD CONSTRAINT returns_order_fk FOREIGN KEY (order_id, merchant_id) REFERENCES public.orders(id, merchant_id) ON DELETE CASCADE;


-- PostgreSQL database dump complete


