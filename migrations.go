package main

import "gorm.io/gorm"

func migrateSchemaDetails(db *gorm.DB) error {
	statements := []string{
		`DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_name = 'products' AND column_name = 'typeform_webhook_secret'
			) THEN
				ALTER TABLE products ADD COLUMN typeform_webhook_secret VARCHAR(64);
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_name = 'products' AND column_name = 'form_id'
			) THEN
				IF NOT EXISTS (
					SELECT 1
					FROM information_schema.columns
					WHERE table_name = 'products' AND column_name = 'typeform_id'
				) THEN
					ALTER TABLE products RENAME COLUMN form_id TO typeform_id;
				ELSE
					UPDATE products
					SET typeform_id = form_id
					WHERE TRIM(COALESCE(typeform_id, '')) = '' AND TRIM(COALESCE(form_id, '')) <> '';
					ALTER TABLE products DROP COLUMN form_id;
				END IF;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_name = 'vendors' AND column_name = 'whatsapp_number'
			) THEN
				ALTER TABLE vendors ADD COLUMN whatsapp_number VARCHAR(30);
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_name = 'vendors' AND column_name = 'email'
			) THEN
				ALTER TABLE vendors ADD COLUMN email VARCHAR(120);
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_schema = 'public' AND table_name = 'vendors' AND column_name = 'status'
			) THEN
				ALTER TABLE public.vendors ADD COLUMN status VARCHAR(20) DEFAULT 'active';
			END IF;
			UPDATE public.vendors
			SET status = 'active'
			WHERE status IS NULL OR TRIM(status) = '';
			ALTER TABLE public.vendors ALTER COLUMN status SET DEFAULT 'active';
			ALTER TABLE public.vendors ALTER COLUMN status SET NOT NULL;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_vendors_status') THEN
				ALTER TABLE vendors
				ADD CONSTRAINT chk_vendors_status CHECK (status IN ('active', 'suspended'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF EXISTS (
				SELECT 1
				FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = 'leads'
			) AND NOT EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_schema = 'public' AND table_name = 'leads' AND column_name = 'vendor_phone'
			) THEN
				ALTER TABLE leads ADD COLUMN vendor_phone VARCHAR(30);
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_name = 'message_log' AND column_name = 'confirmation_at'
			) THEN
				ALTER TABLE message_log ADD COLUMN confirmation_at TIMESTAMP WITH TIME ZONE;
			END IF;
		END $$`,
		// leads: id UUID as primary key (kolom pertama); lead_id unique business key (WL_DDMMYYNNN).
		// Drop FKs that depend on leads_pkey before changing PK, then re-add them (lead_id stays unique).
		`DO $$
		DECLARE
			leads_exist boolean;
			col_exists boolean;
			col_type text;
		BEGIN
			SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'leads') INTO leads_exist;
			IF NOT leads_exist THEN
				CREATE TABLE leads (
					id UUID NOT NULL DEFAULT gen_random_uuid(),
					lead_id VARCHAR(32) NOT NULL,
					product_id VARCHAR(32) NOT NULL,
					status VARCHAR(20) DEFAULT 'Unassigned',
					name VARCHAR(120) NOT NULL,
					phone VARCHAR(30),
					email VARCHAR(255),
					ig_tiktok VARCHAR(120),
					vendor_phone VARCHAR(30),
					city VARCHAR(120),
					information TEXT,
					voucher_code VARCHAR(64),
					utm_source VARCHAR(120),
					utm_medium VARCHAR(120),
					purchased VARCHAR(10),
					terms_accepted VARCHAR(10),
					remark VARCHAR(255),
					created_at TIMESTAMP WITH TIME ZONE,
					updated_at TIMESTAMP WITH TIME ZONE,
					PRIMARY KEY (id),
					CONSTRAINT uni_leads_lead_id UNIQUE (lead_id)
				);
			END IF;

			-- Drop FKs that reference leads(lead_id) so we can drop leads_pkey
			ALTER TABLE lead_trx DROP CONSTRAINT IF EXISTS fk_lead_trx_lead;
			ALTER TABLE notifications DROP CONSTRAINT IF EXISTS fk_notifications_lead;
			ALTER TABLE message_log DROP CONSTRAINT IF EXISTS fk_message_log_lead;

			SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'leads' AND column_name = 'id') INTO col_exists;
			IF NOT col_exists THEN
				ALTER TABLE leads ADD COLUMN id UUID DEFAULT gen_random_uuid() NOT NULL;
				ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_pkey;
				ALTER TABLE leads ADD PRIMARY KEY (id);
				IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uni_leads_lead_id') THEN
					ALTER TABLE leads ADD CONSTRAINT uni_leads_lead_id UNIQUE (lead_id);
				END IF;
			ELSIF col_exists THEN
				SELECT data_type INTO col_type FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'leads' AND column_name = 'id';
				IF col_type = 'bigint' THEN
					ALTER TABLE leads ADD COLUMN id_new UUID DEFAULT gen_random_uuid();
					UPDATE leads SET id_new = gen_random_uuid();
					ALTER TABLE leads ALTER COLUMN id_new SET NOT NULL;
					ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_pkey;
					ALTER TABLE leads DROP COLUMN id;
					ALTER TABLE leads RENAME COLUMN id_new TO id;
					ALTER TABLE leads ADD PRIMARY KEY (id);
					IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uni_leads_lead_id') THEN
						ALTER TABLE leads ADD CONSTRAINT uni_leads_lead_id UNIQUE (lead_id);
					END IF;
				END IF;
			END IF;

			-- Re-add FKs (lead_id is now UNIQUE, so FK is valid)
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_lead_trx_lead') THEN
				ALTER TABLE lead_trx ADD CONSTRAINT fk_lead_trx_lead FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE CASCADE ON UPDATE CASCADE;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_notifications_lead') THEN
				ALTER TABLE notifications ADD CONSTRAINT fk_notifications_lead FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE SET NULL ON UPDATE CASCADE;
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_message_log_lead') THEN
				ALTER TABLE message_log ADD CONSTRAINT fk_message_log_lead FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE CASCADE ON UPDATE CASCADE;
			END IF;

			-- Nama constraint unique = uni_leads_lead_id agar sama dengan GORM AutoMigrate
			ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_lead_id_key;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uni_leads_lead_id') THEN
				ALTER TABLE leads ADD CONSTRAINT uni_leads_lead_id UNIQUE (lead_id);
			END IF;
		END $$`,
		// Reorder leads columns so id is first (PostgreSQL: recreate table with desired column order).
		`DO $$
		DECLARE
			first_col text;
		BEGIN
			SELECT column_name INTO first_col FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'leads' ORDER BY ordinal_position LIMIT 1;
			IF first_col IS NULL OR first_col != 'id' THEN
				-- Drop FKs that reference leads
				ALTER TABLE lead_trx DROP CONSTRAINT IF EXISTS fk_lead_trx_lead;
				ALTER TABLE notifications DROP CONSTRAINT IF EXISTS fk_notifications_lead;
				ALTER TABLE message_log DROP CONSTRAINT IF EXISTS fk_message_log_lead;

				ALTER TABLE leads DROP CONSTRAINT IF EXISTS uni_leads_lead_id CASCADE;
				ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_lead_id_key CASCADE;

				-- Create leads_new with id first, then lead_id, then rest (match existing types)
				CREATE TABLE leads_new (
					id UUID NOT NULL,
					lead_id VARCHAR(32) NOT NULL,
					product_id VARCHAR(32) NOT NULL,
					status VARCHAR(20) DEFAULT 'Unassigned',
					name VARCHAR(120) NOT NULL,
					phone VARCHAR(30),
					email VARCHAR(255),
					ig_tiktok VARCHAR(120),
					vendor_phone VARCHAR(30),
					city VARCHAR(120),
					information TEXT,
					voucher_code VARCHAR(64),
					utm_source VARCHAR(120),
					utm_medium VARCHAR(120),
					purchased VARCHAR(10),
					terms_accepted VARCHAR(10),
					remark VARCHAR(255),
					created_at TIMESTAMP WITH TIME ZONE,
					updated_at TIMESTAMP WITH TIME ZONE,
					PRIMARY KEY (id),
					CONSTRAINT uni_leads_lead_id UNIQUE (lead_id)
				);

				INSERT INTO leads_new (id, lead_id, product_id, status, name, phone, email, ig_tiktok, vendor_phone, city, information, voucher_code, utm_source, utm_medium, purchased, terms_accepted, remark, created_at, updated_at)
				SELECT id, lead_id, product_id, status, name, phone, email, ig_tiktok, vendor_phone, city, information, voucher_code, utm_source, utm_medium, purchased, terms_accepted, remark, created_at, updated_at FROM leads;

				DROP TABLE leads;
				ALTER TABLE leads_new RENAME TO leads;

				CREATE INDEX IF NOT EXISTS idx_leads_status ON leads (status);
				CREATE INDEX IF NOT EXISTS idx_leads_created_at ON leads (created_at DESC);
				CREATE INDEX IF NOT EXISTS idx_leads_product_id ON leads (product_id);

				ALTER TABLE lead_trx ADD CONSTRAINT fk_lead_trx_lead FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE CASCADE ON UPDATE CASCADE;
				ALTER TABLE notifications ADD CONSTRAINT fk_notifications_lead FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE SET NULL ON UPDATE CASCADE;
				ALTER TABLE message_log ADD CONSTRAINT fk_message_log_lead FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE CASCADE ON UPDATE CASCADE;
			END IF;
		END $$`,
		`ALTER TABLE users ALTER COLUMN role SET DEFAULT 'Staff'`,
		`ALTER TABLE users ALTER COLUMN role SET NOT NULL`,
		`ALTER TABLE leads ALTER COLUMN status SET DEFAULT 'Unassigned'`,
		`ALTER TABLE leads ALTER COLUMN status SET NOT NULL`,
		`ALTER TABLE vendor_config ALTER COLUMN distribution_type SET DEFAULT 'by_alphabet'`,
		`ALTER TABLE vendor_config ALTER COLUMN distribution_type SET NOT NULL`,
		`ALTER TABLE notifications ALTER COLUMN type SET NOT NULL`,
		`ALTER TABLE message_log ALTER COLUMN provider SET DEFAULT 'waha'`,
		`ALTER TABLE message_log ALTER COLUMN provider SET NOT NULL`,
		`ALTER TABLE message_log ALTER COLUMN status SET DEFAULT 'pending'`,
		`ALTER TABLE message_log ALTER COLUMN status SET NOT NULL`,
		`ALTER TABLE typeform_trx ALTER COLUMN status SET DEFAULT 'pending'`,
		`ALTER TABLE typeform_trx ALTER COLUMN status SET NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_notifications_lead_id ON notifications (lead_id)`,
		`CREATE INDEX IF NOT EXISTS idx_message_log_lead_id ON message_log (lead_id)`,
		`CREATE INDEX IF NOT EXISTS idx_message_log_vendor_id ON message_log (vendor_id)`,
		`CREATE INDEX IF NOT EXISTS idx_message_log_created_at ON message_log (created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_lead_trx_assigned_by_user_id ON lead_trx (assigned_by_user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_vendor_performance_recorded_at ON vendor_performance (recorded_at)`,
		`CREATE INDEX IF NOT EXISTS idx_leads_status ON leads (status)`,
		`CREATE INDEX IF NOT EXISTS idx_leads_created_at ON leads (created_at DESC)`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_users_role') THEN
				ALTER TABLE users
				ADD CONSTRAINT chk_users_role CHECK (role IN ('Admin', 'Staff'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_vendor_config_distribution_type') THEN
				ALTER TABLE vendor_config
				ADD CONSTRAINT chk_vendor_config_distribution_type
				CHECK (distribution_type IN ('by_alphabet', 'by_performance'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_leads_status') THEN
				ALTER TABLE leads
				ADD CONSTRAINT chk_leads_status CHECK (status IN ('Assigned', 'Unassigned'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_leads_purchased') THEN
				ALTER TABLE leads
				ADD CONSTRAINT chk_leads_purchased CHECK (purchased IS NULL OR purchased IN ('Ya', 'Tidak'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_leads_terms_accepted') THEN
				ALTER TABLE leads
				ADD CONSTRAINT chk_leads_terms_accepted
				CHECK (terms_accepted IS NULL OR terms_accepted IN ('Ya', 'Tidak'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_notifications_type') THEN
				ALTER TABLE notifications
				ADD CONSTRAINT chk_notifications_type
				CHECK (type IN ('Export Ready', 'Lead Assigned', 'Assignment', 'Reminder', 'System'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_message_log_recipient_type') THEN
				ALTER TABLE message_log
				ADD CONSTRAINT chk_message_log_recipient_type
				CHECK (recipient_type IN ('dealer', 'customer'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_message_log_status') THEN
				ALTER TABLE message_log
				ADD CONSTRAINT chk_message_log_status
				CHECK (status IN ('pending', 'sent', 'failed', 'skipped'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_typeform_trx_status') THEN
				ALTER TABLE typeform_trx
				ADD CONSTRAINT chk_typeform_trx_status
				CHECK (status IN ('pending', 'processed', 'failed'));
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_refresh_tokens_user') THEN
				ALTER TABLE refresh_tokens
				ADD CONSTRAINT fk_refresh_tokens_user
				FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_leads_product') THEN
				ALTER TABLE leads
				ADD CONSTRAINT fk_leads_product
				FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE RESTRICT ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_vendor_performance_vendor') THEN
				ALTER TABLE vendor_performance
				ADD CONSTRAINT fk_vendor_performance_vendor
				FOREIGN KEY (vendor_id) REFERENCES vendors(id) ON DELETE CASCADE ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_lead_trx_lead') THEN
				ALTER TABLE lead_trx
				ADD CONSTRAINT fk_lead_trx_lead
				FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE CASCADE ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_lead_trx_vendor') THEN
				ALTER TABLE lead_trx
				ADD CONSTRAINT fk_lead_trx_vendor
				FOREIGN KEY (vendor_id) REFERENCES vendors(id) ON DELETE RESTRICT ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_lead_trx_assigned_by_user') THEN
				ALTER TABLE lead_trx
				ADD CONSTRAINT fk_lead_trx_assigned_by_user
				FOREIGN KEY (assigned_by_user_id) REFERENCES users(id) ON DELETE SET NULL ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_notifications_user') THEN
				ALTER TABLE notifications
				ADD CONSTRAINT fk_notifications_user
				FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_notifications_lead') THEN
				ALTER TABLE notifications
				ADD CONSTRAINT fk_notifications_lead
				FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE SET NULL ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_message_log_lead') THEN
				ALTER TABLE message_log
				ADD CONSTRAINT fk_message_log_lead
				FOREIGN KEY (lead_id) REFERENCES leads(lead_id) ON DELETE CASCADE ON UPDATE CASCADE;
			END IF;
		END $$`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_message_log_vendor') THEN
				ALTER TABLE message_log
				ADD CONSTRAINT fk_message_log_vendor
				FOREIGN KEY (vendor_id) REFERENCES vendors(id) ON DELETE SET NULL ON UPDATE CASCADE;
			END IF;
		END $$`,
		// Webhook leads (e.g. Typeform forms without "Purchased"/"Terms accepted" questions) insert
		// empty string for these columns; relax the check constraints to also allow ''.
		`DO $$
		BEGIN
			IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_leads_purchased') THEN
				ALTER TABLE leads DROP CONSTRAINT chk_leads_purchased;
			END IF;
			ALTER TABLE leads
			ADD CONSTRAINT chk_leads_purchased CHECK (purchased IS NULL OR purchased IN ('', 'Ya', 'Tidak'));
		END $$`,
		`DO $$
		BEGIN
			IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_leads_terms_accepted') THEN
				ALTER TABLE leads DROP CONSTRAINT chk_leads_terms_accepted;
			END IF;
			ALTER TABLE leads
			ADD CONSTRAINT chk_leads_terms_accepted CHECK (terms_accepted IS NULL OR terms_accepted IN ('', 'Ya', 'Tidak'));
		END $$`,
	}

	for _, stmt := range statements {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}

	return nil
}
