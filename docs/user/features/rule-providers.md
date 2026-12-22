[简体中文](rule-providers.zh-CN.md) | English

[User guide](../README.en.md)

# Rule providers

Maintain rule files in the dashboard so Clash / Mihomo subscriptions download them from your instance instead of having every client contact the upstream repository directly.

## Create and maintain a rule provider

Open **Rule providers** and choose **New rule provider**. The filename determines the last part of the public download URL: `office.yaml` is served at `/ruleset/office.yaml`. A display name only helps identify the record in the dashboard. Filenames must start with a letter or digit, contain only letters, digits, dots, underscores and hyphens, be at most 64 characters long, and be unique.

- **Manual**: edit the text directly or import a local file into the editor, then save to publish it.
- **Remote**: enter an HTTP(S) source URL and a refresh interval. Saving fetches the source immediately; subsequent updates run on that interval. You can also refresh one record at any time. The minimum interval is 5 minutes.
- **Source URL**: enter the original HTTP(S) URL or a CDN URL. GitHub files can use the fetch-proxy setting below. Loopback, private-network and cloud-metadata destinations are rejected; redirect destinations are checked as well.

Choose **Text** or **Binary / MRS** as the content type. Existing records default to text. Text remains UTF-8 and limited to 4 MiB. Binary files are hosted as original bytes, not converted to MRS or another format, and are served as `application/octet-stream`; the same 4 MiB limit applies.

File imports and remote URLs suggest a content type from known suffixes: `.mrs` selects binary; `.txt`, `.yaml`, `.ini`, `.conf`, `.rules`, `.sgmodule`, `.pac` and other known text suffixes select text. URL queries and fragments are ignored. Unknown suffixes keep your selection. A manually selected type takes priority over filename suggestions; switching types retains the original imported file and validates UTF-8 before showing it as text. Suffixes are only a convenience: the server does not trust file extensions. Text imports reject invalid UTF-8; scripts and HTML are never executed or rendered.

The text editor shows line numbers and selects syntax highlighting from the filename or content. It flags YAML and JavaScript syntax errors as you type. Cached text from a remote source is read-only.

Manual binary edits retain the existing file unless a replacement is selected. Remote binary providers fetch their source directly without a local upload. Binary files must not be empty. Changing a remote provider’s content type fetches the new format before updating the record; failure leaves both its configuration and cached content unchanged.

Manual text files may be empty; an empty remote response is a fetch failure. The list shows each record's source, size, update time and latest fetch error. Editing, individual refreshes and deletion are dashboard actions. The scheduler checks for due updates once per minute; failed attempts also wait for the configured interval before the next due check.

Files are stored without execution or extraction. Binary downloads use `Content-Disposition: attachment`; all downloads use `X-Content-Type-Options: nosniff` and a sandboxed Content Security Policy. These controls do not scan files for malware.

## Refresh all remote providers

Choose **Refresh all remote providers** at the top of the page to refresh every remote record. Manual records are not included.

When the operation completes, review the success and failure counts and the reason for each failed record; a completed bulk request does not mean every fetch succeeded. A failed fetch does not replace existing content or undo successful updates to other records. Correct the source URL, then refresh the failed record individually.

Canceling a bulk request stops pending work without advancing those providers’ retry intervals. Database backup imports also restore text and binary rule-provider contents.

## Use a fetch proxy when GitHub is unreachable

Choose a mode under **GitHub fetch proxy**. Changes are saved automatically:

- **No proxy (direct)**: the default; request the source URL directly.
- **Select an available server automatically**: try the built-in accelerators and use the first valid result.
- **A specific accelerator**: use only that server. A failure is reported without silently trying other servers or a direct connection.

Choose **Test availability** to see each built-in server's connectivity and latency for a fixed public GitHub test file. Passing the test does not guarantee access to every repository file; check each provider's actual refresh result.

The setting applies to fetching on save, individual refreshes, bulk refreshes and scheduled refreshes. Recognized repository file links include `raw.githubusercontent.com/owner/repo/ref/path`, `github.com/owner/repo/raw/ref/path` and `/blob/ref/path`. jsDelivr servers use `/gh/owner/repo@ref/path`; forwarding servers prefix the file URL with the selected server's URL. Other websites and URLs already pointing to a CDN are fetched unchanged.

The original source URL is retained: **Copy remote URL** still copies it, and the public hosted URL is unchanged. If all automatic attempts fail, the previous content remains available. HTML error pages returned by accelerators are not published as rules.

Accelerators are third parties that can see the request URL and returned content. Use public rule files only, not links containing private tokens. This is an instance-wide rule-provider setting stored in the database and retained after restart.

## Reference a provider in a subscription template

**Copy remote URL** beside a remote source copies its upstream URL. **Copy download URL** copies the public URL hosted by this instance. Download links use the subscription address configured in application settings first; when it is empty, they use the browser origin.

Copy the download URL beside a record and use it in your template. The domain and rule name below are examples:

```yaml
rule-providers:
  office:
    type: http
    behavior: classical
    format: yaml
    url: https://sub.example.org/ruleset/office.yaml
    path: ./providers/office.yaml
    interval: 86400
rules:
  - RULE-SET,office,DIRECT
```

Set `behavior` and `format` to match the file content. The client's `interval` controls when it fetches from SublinkPro; the dashboard refresh interval controls when SublinkPro fetches from the remote source. They are independent.

`GET /ruleset/:name` and `HEAD /ruleset/:name` do not require a dashboard login and support `Last-Modified` / `If-Modified-Since` conditional requests. A remote provider with no successfully fetched content returns HTTP 503; a failed update after an earlier success continues to serve the old content. Unknown filenames return HTTP 404. Do not store passwords, subscription tokens or other secrets in these files: anyone who knows the URL can read them. Renaming a file changes its URL, so update any referring templates. Deleting a provider stops serving that file.

Published files are preloaded into the existing in-memory cache at startup. Downloads normally read memory rather than querying the database; successful writes and backup imports synchronize the cache. The database remains the persistent source.

## Scope and reference

The [Miaomiaowu project](https://github.com/iluobei/miaomiaowu) informed the manual / remote sources, individual refresh, scheduled fetching and public download flow. SublinkPro implements these with its own dashboard, authorization and scheduling, and adds bulk refresh of all remote providers.

Built-in GitHub accelerators are supported; custom accelerators and per-provider proxy nodes are not. All outbound requests still validate their destination addresses. New installations start without preloaded providers and do not import another instance's data automatically.

Acceptance focuses on publishing manual content, refreshing remote content, excluding manual records from bulk refresh, retaining old content on failure and allowing unauthenticated public downloads. All management endpoints remain authenticated and restricted in demo mode; public downloads are not demo-restricted.
