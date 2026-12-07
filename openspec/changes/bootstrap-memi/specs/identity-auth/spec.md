# Spec Delta

## Purpose
Establish who is acting on the collective memory: human users authenticate with email and password in the browser, and agents authenticate with personal API tokens that resolve to a user and a named token.

## ADDED Requirements

### Requirement: User registration
The system SHALL allow a person to create an account with a display name, a unique email (case-insensitive) and a password of at least 10 characters. Registration SHALL be allowed when open signup is enabled by configuration, or when the person arrives with a valid collection invite. On registration the system SHALL create the user's personal collection.

#### Scenario: Successful signup
- **WHEN** a visitor submits name "Ana", email "Ana@Example.com" and a 12-character password while signup is open
- **THEN** an account with email "ana@example.com" exists, a personal collection owned by Ana exists, and the visitor is signed in

#### Scenario: Duplicate email
- **WHEN** a visitor signs up with an email that already belongs to an account (in any letter case)
- **THEN** the signup is rejected with a message that the email is already registered and no account is created

#### Scenario: Signup closed without invite
- **WHEN** open signup is disabled and a visitor without a valid invite opens the signup page
- **THEN** the system refuses to create an account and explains that an invite is required

#### Scenario: Weak password
- **WHEN** a visitor submits a password shorter than 10 characters
- **THEN** the signup is rejected and no account is created

### Requirement: Password login and sessions
The system SHALL authenticate users by email and password and establish a browser session carried in an HttpOnly cookie. Sessions SHALL expire after 30 days and SHALL be revocable by logging out. Passwords SHALL be stored only as salted adaptive hashes. Session secrets SHALL be stored only as hashes.

#### Scenario: Successful login
- **WHEN** a user submits a correct email and password
- **THEN** a session cookie is set (HttpOnly, SameSite=Lax, Secure when served over HTTPS) and the user is redirected to the app

#### Scenario: Wrong credentials
- **WHEN** a login is attempted with an unknown email or a wrong password
- **THEN** the same generic "invalid email or password" error is shown in both cases

#### Scenario: Repeated failures are throttled
- **WHEN** more than 10 failed logins for the same email or client address occur within 15 minutes
- **THEN** further attempts are rejected with a "too many attempts" error until the window passes

#### Scenario: Logout
- **WHEN** a signed-in user logs out
- **THEN** the session is deleted server-side and the cookie is cleared, and reusing the old cookie is treated as signed out

### Requirement: Cross-site request protection
State-changing browser requests (any method other than GET, HEAD, OPTIONS) authenticated by a session cookie SHALL be rejected when they originate from a different site.

#### Scenario: Cross-origin form post
- **WHEN** a page on another origin submits a POST form to the app using the victim's session cookie
- **THEN** the request is rejected with HTTP 403 and no change is made

### Requirement: API token creation
A signed-in user SHALL be able to create named API tokens (for example "Claude on laptop") with a scope of `read` or `write` (write includes read) and an optional default collection. The token secret SHALL be shown exactly once at creation, start with the prefix `memi_`, and be stored only as a hash.

#### Scenario: Create token
- **WHEN** a user creates a token named "Claude on laptop" with scope write
- **THEN** the full secret starting with `memi_` is displayed once, and later listings show only its name, scope, a short prefix and timestamps

### Requirement: API token listing and revocation
Users SHALL be able to list their tokens (name, scope, prefix, created, last used) and revoke them.

#### Scenario: Revoke token
- **WHEN** a user revokes a token
- **THEN** it disappears from active use and requests bearing it are rejected

### Requirement: API tokens identify the caller
A request bearing a valid, non-revoked token SHALL act as the token's owner, and the system SHALL record the token's last-used time.

#### Scenario: Token authenticates as its owner
- **WHEN** an agent calls the MCP endpoint or REST API with `Authorization: Bearer <token>`
- **THEN** the request acts as the token's owner, and any entries written record both the owner and the token name

#### Scenario: Revoked or invalid token
- **WHEN** a request presents a revoked, unknown or malformed token
- **THEN** it is rejected with HTTP 401 and no data is returned

#### Scenario: Read-only token cannot write
- **WHEN** a token with scope read attempts to create, update or delete anything
- **THEN** the operation is refused with a permission error and nothing changes

### Requirement: Account management
A signed-in user SHALL be able to change their display name and change their password (requiring the current password). Changing the password SHALL end all other sessions of that user.

#### Scenario: Change password
- **WHEN** a user submits the correct current password and a valid new password
- **THEN** the password is updated and other active sessions for that user are signed out
