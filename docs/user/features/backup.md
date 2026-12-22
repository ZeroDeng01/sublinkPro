[简体中文](backup.zh-CN.md) | English

[Guide index](../README.en.md)

# System Backup

SublinkPro supports downloading a current system backup, retaining backups on the server, and uploading backups to WebDAV or S3-compatible storage. All options use the existing ZIP backup format.

## Download and local backup

As an administrator, choose **System Backup** from the avatar menu in the upper right to open **Settings → Backup**. In Settings, look under **More** if the tab is hidden. On mobile, choose **Backup** from the dropdown at the top.

Select **Download fresh system backup** in the local backup section to download a ZIP to your computer, or create a persistent backup in the server backup directory (by default `backups/` alongside `db/`) and download it from the local backup list.

- Enable a separate local schedule if desired (default 03:00 daily).
- The local retention count defaults to 10 and can be set to 0–1000; 0 means unlimited retention.
- Historical backups are excluded from new ZIPs. The local backup directory defaults to `backups/` alongside the effective data directory. Set `--backup /mnt/backup/sublinkpro`, `SUBLINK_BACKUP_PATH`, or `backup_path` in `db/config.yaml` to override it (in that order of precedence). All local backup operations use this directory. In Docker, mount `./backups:/app/backups` or mount your custom directory at the configured container path. Do not set the backup directory to the data directory itself or inside the template directory, which is replaced during restore.
- Select **Restore** next to a saved local ZIP to restore directly, or use the existing database migration workflow with a downloaded ZIP. The original saved backup is retained.

## WebDAV

1. Sign in as an administrator and open **Settings → Backup**.
2. Enter the WebDAV URL, username, password or app password, and remote directory.
3. Select **Test connection** to confirm that the account can read the remote directory. Missing directories are created during upload when possible.
4. Select **Save settings**.
5. Optionally enable **scheduled backup** and choose a 5-field cron expression, for example `0 3 * * *` for 03:00 every day.
6. Select **Back up to WebDAV now** to create and upload a ZIP immediately.
7. Choose a ZIP from the remote backup list and confirm the overwrite warning to restore it.

Example WebDAV URL:

```text
https://dav.example.com/remote.php/dav/files/username
```

Example remote directory:

```text
SublinkPro/backups
```

Do not put credentials, query parameters, or fragments in the URL. Missing remote directories are created one level at a time with WebDAV `MKCOL` when the server permits it.

## S3-compatible storage

Generic S3-compatible storage is the default; use it for Amazon S3, Cloudflare R2, MinIO, or other services. Alibaba Cloud OSS defaults to `cn-beijing`; choose a region from the [official public-cloud list](https://help.aliyun.com/zh/oss/user-guide/regions-and-endpoints) or enter one manually. Changing the region fills the compatible endpoint, for example `https://s3.oss-cn-beijing.aliyuncs.com`, which can still be edited. Fill in the region, bucket, access key ID, and secret access key. Set the object prefix (default `SublinkPro`), path-style addressing if required, and the timeout. HTTPS and public network targets are required by default. The optional public access prefix (bucket/CDN URL) generates copyable backup links; the Alibaba Cloud recommendation is `https://<bucket>.oss-<region>.aliyuncs.com`. It does not affect signed requests or change permissions.

The connection test performs PutObject with the current form without saving settings, overwriting `connection-test.txt` under the configured object prefix. Listing and downloading backups additionally require the corresponding read permissions. Save settings after the test, then upload immediately or enable an independent cron schedule. The list shows ZIP files under the configured prefix; download a file or restore it through database migration. S3 has its own retention count, or use your storage service's lifecycle settings. Backups contain sensitive data; a private bucket is recommended. Public links are usable only as permitted by the storage service, and authenticated downloads remain available.

## Backup contents

The ZIP contains the same data as a fresh local backup.

- `db/`: the current data directory and a database snapshot;
- `template/`: the template directory;
- the re-downloadable `GeoLite2-City.mmdb` file is excluded.

Immediate downloads, local storage, WebDAV and S3 support SQLite, MySQL and PostgreSQL. Manual and scheduled backups use the same ZIP format.

- SQLite snapshots include committed WAL data.
- MySQL and PostgreSQL export application table definitions and data to `db/mysql.sql` or `db/postgresql.sql`. The SQL includes indexes, constraints, and auto-increment or sequence definitions. Import the file with `mysql` or `psql` into an empty database of the same engine. The SQL creates the tables during import. For a dump from `mariadb-dump`, use the MariaDB client or import it with `mysql --binary-mode`. Use the PostgreSQL client version that produced the file or a newer compatible version.
- Use System Backup or Data Migration to restore business data into any supported database. The application accepts ZIPs containing current SQL backups, earlier data-only SQL backups, or SQLite snapshots. The restore scope is described below. Keep separate server backups for database accounts, permissions and tables belonging to other applications.

MySQL uses `mysqldump` or `mariadb-dump` for both schema and data. PostgreSQL uses `pg_dump` for table definitions. Docker includes both client packages. For binary installations, install the appropriate compatible tool on the service PATH. Use a PostgreSQL client major version at least as new as the server.

## Retention and task history

Local, WebDAV and S3 each have independent retention settings (default 10 for local, 0 for remote storage; 0 means unlimited). After a successful backup, the service keeps the specified newest system-generated ZIPs by modification time. Other files are not removed. Remote cleanup requires delete permission. If cleanup fails, the newly created backup remains and the task reports the failure.

Generating and downloading a current backup, local creation, and remote uploads create manual task records. Downloading historical files does not create a backup task.

## Scheduled backup

Local, WebDAV, and S3 schedules can be enabled independently. Each job creates the same ZIP used by the manual backup action and saves it to its configured destination.

- The schedule uses a standard 5-field cron expression (`minute hour day month weekday`).
- Saving backup settings hot-reloads the corresponding job without restarting the process.
- Restoring a backup preserves the current instance's local, WebDAV, and S3 backup settings and schedules.
- Overlapping backups to the same destination are rejected.
- Scheduled tasks appear in the task center as `local_backup`, `webdav_backup`, or `s3_backup`.

## Restore behavior

A restore copies the selected local ZIP or downloads the remote ZIP to the server's temporary migration directory, then reuses the database migration task:

- current business data is overwritten;
- the template directory in the ZIP is restored;
- restoring access keys and subscription access logs is optional;
- the current instance's JWT, Cloudflare Tunnel, local and remote backup settings, and proxy gateway configuration (including accounts, listeners, and routing policies) are preserved. The preserved credentials keep their local encryption key;
- the backup's API encryption key is imported alongside encrypted business data. If it is missing, the task keeps the current data key and reports a warning;
- signing in again or restarting the instance may be required afterward.

Back up the current instance before restoring. Progress and results are available in the task center.

If an imported AI API Key cannot be decrypted, open `Settings -> AI Assistant` to enter a new key, test it, and save. An explicit instance API encryption key in the environment or configuration file still takes precedence on restart.

When the migration reloads runtime settings, the proxy gateway closes existing connections and starts from the current instance's saved configuration if enabled. After restoring, check that specific-node selections and candidate pools still match the restored nodes.

## Security

- All backup settings and endpoints are administrator-only and disabled in demo mode.
- WebDAV passwords and S3 secret access keys are encrypted with the destination's local key, which defaults to the instance API encryption key. API responses omit plaintext secrets.
- Backups may contain account data, access keys, node credentials, private keys, and other sensitive information.
- HTTPS is required by default. HTTP is accepted only after an explicit opt-in and should be used only on a trusted isolated network.
- Loopback, private, and reserved addresses are rejected by default. Explicitly enable private-network access only for a trusted private NAS.
- Remote clients never follow redirects; same-origin `MKCOL` collection redirects are accepted without a follow-up request. Remote filenames must be a single `.zip` filename.
- Each backup ZIP is limited to 1 GiB. Stored backups and immediate MySQL and PostgreSQL downloads must also fit the restore limits: 10,000 entries, 2 GiB per file, and 4 GiB total uncompressed. Each remote list shows at most the newest 200 ZIP files.

## Current scope

Immediate downloads, scheduled local and remote backups, independent retention policies, and task history are supported.
