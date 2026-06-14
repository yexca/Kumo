ALTER TABLE upload_batches ADD COLUMN upload_kind TEXT NOT NULL DEFAULT 'multi';
ALTER TABLE upload_batches ADD COLUMN display_name TEXT NULL;
ALTER TABLE upload_batches ADD COLUMN source_folder_name TEXT NULL;

CREATE INDEX IF NOT EXISTS idx_upload_batches_uploader_created ON upload_batches(uploader_user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_upload_batch_items_batch_id ON upload_batch_items(batch_id);
CREATE INDEX IF NOT EXISTS idx_upload_batch_items_image_id ON upload_batch_items(image_id);
