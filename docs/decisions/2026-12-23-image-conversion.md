# Converting uploads with Go libraries

**Why:** Browsers cannot show HEIC, TIFF, PSD and others, and many files have the
wrong extension or type, such as WebP saved as `.jpg`. So the backend reads the
format from the content and stores only JPEG, PNG and GIF.

ffmpeg was considered. The version in the production image (5.1) cannot join the
tiles of HEIC photos. It would also run a large native program on untrusted
files. The HEIC, AVIF, WebP and JPEG XL decoders used instead are WASM in a
sandbox. ffmpeg makes sense again if videos are added.

**Consequences:**

- Lossless formats (BMP, TIFF, ICO, PSD) become PNG. The others become JPEG, or
  PNG if they are transparent. Animated WebP and AVIF become GIF, which is much
  larger and has 256 colors per frame.
- The original file is not kept. Color profiles and EXIF data are lost.
- SVG is not supported: the Go renderers leave out text without an error.
- Animated JPEG XL and HEIC keep only one frame.
- Images over 100 megapixels, counting all frames, are not converted.
- `Detect` in `backend/internal/image/convert` and `detectFormat` in
  `frontend/lib/image/imageFormats.ts` must recognise the same formats.
