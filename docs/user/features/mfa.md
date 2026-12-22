[简体中文](mfa.zh-CN.md) | English

[Guide index](../README.en.md)

# Multi-Factor Authentication (TOTP MFA) & Passkeys

SublinkPro supports TOTP-based multi-factor authentication and WebAuthn Passkeys for passwordless sign-in, strengthening admin account security while streamlining everyday logins.

## Usage Flow

### 1. Enable TOTP

Open:

`Settings -> Personal Settings -> Security Settings`

The Personal Settings page currently has two sections:

- **Basic Profile**: change username and nickname
- **Security Settings**: manage TOTP, recovery codes, and other security related operations

Password changes are no longer mixed into the profile form. Use the **Change Password** button at the top of the page to open a separate dialog.

Then complete these steps:

1. Open `Security Settings`.
2. Enter the current password.
3. Scan the QR code with an authenticator app.
4. Enter the current 6 digit dynamic code.
5. Save the generated recovery codes.

Supported authenticators include:

- Google Authenticator
- Microsoft Authenticator
- 1Password
- Aegis
- Other apps compatible with standard TOTP

### 2. Verify during login

After enabling TOTP, login has two steps:

1. Username + password + CAPTCHA
2. TOTP dynamic code or recovery code

If you cannot access the authenticator, use a recovery code to sign in.

## Recovery Codes

Recovery codes are for emergency login when the authenticator is lost, the phone is broken, or temporary access is unavailable.

Notes:

- Each recovery code can be used once.
- Recovery codes can be used for login only **after TOTP is fully enabled**.
- Old recovery codes become invalid immediately after regeneration.
- Printing or storing recovery codes offline is recommended.

## Second Confirmation for Sensitive Operations

When TOTP is enabled on an account, these operations require the current dynamic code again:

- Change password
- Change username or nickname
- Disable TOTP
- Regenerate recovery codes
- Rebind TOTP
- Add or delete Passkeys

Where:

- **Username / nickname changes** are done in `Basic Profile`.
- **Password changes** use the top button and separate dialog.
- **TOTP operations** are done in `Security Settings`.

This prevents someone who already has a login session from directly changing account security settings.

## What if the Authenticator Is Lost

Recommended recovery order:

1. **Use a recovery code first**.
2. After signing in, rebind TOTP and save new recovery codes.
3. If recovery codes are also lost, contact operations staff to use the restricted emergency reset flow.

## Operations Emergency Reset

SublinkPro provides a restricted break glass mechanism, not a global MFA bypass.

### Prerequisite

Operations staff must set this environment variable:

```bash
SUBLINK_MFA_RESET_SECRET=your-break-glass-secret
```

### Characteristics

- Environment variable only
- Tokens should have expiration times
- Reset still requires the target user's username and password
- Only clears TOTP for that account, with no direct login capability

### Suitable scenarios

- User lost the authenticator
- User has no usable recovery code
- Operations staff need to help restore access

## Passkeys (WebAuthn)

SublinkPro supports standard WebAuthn Passkeys so you can sign in without a password using device biometrics (Touch ID, Face ID, Windows Hello), hardware security keys (such as YubiKey), or password managers (such as Bitwarden, 1Password, or iCloud Keychain).

### 1. Add a Passkey

Open:

`Settings -> Personal Settings -> Security Settings -> Passkeys`

Then follow these steps:

1. Click **Add Passkey**.
2. Enter an optional label for the device and verify your current password (and TOTP code if enabled).
3. Click **Continue with device** and follow the browser prompt to register your biometric or security key.

Each account can register up to 20 passkeys, and passkeys can be renamed or deleted at any time.

### 2. Passwordless Sign-in

Once at least one passkey is registered, the login page shows a **Sign in with Passkey** button (requires HTTPS or `localhost`):

- Click the button directly for one-tap discoverable sign-in without entering a username, password, or CAPTCHA.
- Or enter a username first to scope the challenge to that account's passkeys.

### 3. Session Lifetime & Immediate Revocation

Passkey sign-ins share `SUBLINK_EXPIRE_DAYS` (default `14` days) with password sign-ins while binding each session to the specific passkey used:

- **Unified lifetime**: configure `SUBLINK_EXPIRE_DAYS` on the server to adjust JWT expiration for both password and passkey logins.
- **Required user verification (UV)**: passwordless sign-in requires the authenticator to verify the holder (biometrics or PIN).
- **Immediate revocation**: deleting a passkey, changing your password, or changing your username immediately invalidates all sessions issued by that passkey. After changing your username, you can sign in again with the same passkey without re-registering it.

### 4. Reverse Proxy & Multi-Domain Deployments (Optional)

By default, SublinkPro derives the WebAuthn RP ID and origin automatically from the incoming HTTPS `Origin` / `Host` headers.

If you run behind a complex reverse proxy or share credentials across subdomains, you can explicitly set:

```bash
SUBLINK_WEBAUTHN_RP_ID=example.com
SUBLINK_WEBAUTHN_RP_ORIGINS=https://sub.example.com,https://admin.example.com
```

## Security Advice

- Enable TOTP for every admin account, and add Passkeys for phishing-resistant passwordless sign-in.
- Use Cloudflare Turnstile as the preferred login CAPTCHA mode.
- Protect `SUBLINK_JWT_SECRET`, `SUBLINK_API_ENCRYPTION_KEY`, and `SUBLINK_MFA_RESET_SECRET`.
- Don't store recovery codes in plaintext browser notes, chats, or the same place as the account password.
- After emergency reset work is done, rotate `SUBLINK_MFA_RESET_SECRET` as soon as possible.
