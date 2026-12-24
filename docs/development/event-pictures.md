# Pictures of shows

An owner or organizer uploads a picture on the event page of the web app or in the phone app. Guests
see it on the public page and in Discover.

## Where they are stored

Pictures are files in S3-compatible storage. The API writes them, and browsers read them from the
storage's own public address. Without all of these settings the API refuses uploads and the apps do
not offer them:

| Setting | What it is |
| --- | --- |
| `MEDIA_S3_ENDPOINT` | Address of the storage's API, with `https://` |
| `MEDIA_S3_ACCESS_KEY`, `MEDIA_S3_SECRET_KEY` | A key for this bucket and the one for stage plots only |
| `MEDIA_S3_BUCKET` | A bucket that anyone can read from, but not list |
| `MEDIA_S3_REGION` | `us-east-1` unless the storage names another. Cloudflare R2 uses `auto` |
| `MEDIA_PUBLIC_BASE_URL` | Address under which the bucket's files can be read, without a slash at the end |

[Stage plots](tech-sheets.md) are private and need another bucket.

## What happens to a picture

- The browser makes it smaller first: at most 2000 pixels on the longer side, as a JPEG. A file that
  is already smaller goes as it is, and so does a GIF, because it can move. The phone app does not
  change the size.
- The API takes JPEG, PNG, WebP and GIF files with at most 12 MB. It looks at the content and not at
  the name.
- It removes what a camera or an editor wrote into the file, such as the place where a photo was taken,
  the device and comments. The pixels stay as they are. The turn of a JPEG stays too, because
  without it a photo from a phone lies on its side. So does the color profile.
- One person can upload [60 pictures in an hour](request-limits.md).

An event takes its picture only from an upload, not from an address elsewhere. A picture on another
server would tell that server who looks at the page, and its owner could change it after the show
was published. Addresses that were saved before this rule still work until somebody replaces or
removes the picture.

## What it does not do

- **Replacing or removing a picture does not delete the file.** It keeps its address, which works for
  anyone who has it. [Reported pages](../runbooks/reported-pages.md#what-neither-of-them-does) says how
  to delete one.
- Nobody checks what a picture shows. Anyone can [report a page](../runbooks/reported-pages.md).
