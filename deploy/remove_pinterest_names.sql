-- Removes the names the Pinterest seeder used to generate: "pinterest_", the start
-- of the image's hash and its extension. Names given by people are kept.
UPDATE image_metadata
SET filename = ''
WHERE filename = 'pinterest_' || left(hash, 16) || '.' || format;
