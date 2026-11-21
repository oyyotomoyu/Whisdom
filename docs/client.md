# Client

Whisdom uses a React frontend. The main user experience is a conversation workspace similar to common GPT applications: users open the app, see recent conversations, select or start a chat, and ask questions against the approved library.

Admin-only tools are available only to authorized users. Regular users should not see material upload, model teaching, or training path configuration in the client.

---

# Reference Pattern

The client structure should follow the important frontend pattern used in the NexGestion project:

```text
client/src/views
client/src/requests
client/src/locales
```

The same separation should be used in Whisdom:

* `views` contains route-level pages and screen composition.
* `requests` contains typed API request modules.
* `locales` contains translation setup and language keys.

Views must not call `fetch` directly. API access belongs in `requests`. User-visible text must come from `locales`.

---

# Main Experience

## Conversation First

The default authenticated screen is the conversation area.

The client should feel like a private company GPT app:

```text
┌────────────────────────────────────────────┐
│ Sidebar                                    │
│ - New chat          Conversation Area      │
│ - Recent chats      ┌───────────────────┐  │
│ - Search            │ Messages          │  │
│ - Admin tools       │                   │  │
│                     │ Input composer    │  │
└────────────────────────────────────────────┘
```

The conversation area should support:

* New conversation
* Recent conversation list
* Search recent conversations
* Conversation title
* Multi-turn messages
* Streaming or loading response state
* Message retry
* Copy answer
* Source references when RAG is used
* Clear error state when the model or backend fails

The input composer should support:

* Text input
* Submit button
* Keyboard submit behavior
* Disabled state while sending
* Optional file attachment in the future

## Recent Conversations

Recent conversations are visible in the main sidebar or mobile drawer.

Each recent conversation item should show:

* Conversation title
* Last updated time
* Active state
* Delete or archive action when allowed

The most recent conversations should be easy to find without opening an admin page.

---

# User Roles

## Regular User

Regular users can:

* Chat with the AI
* View their recent conversations
* Continue previous conversations
* View answer sources when available

Regular users cannot:

* Upload training materials
* Teach the model corrected answers
* Edit material destination paths
* Manage users or permissions
* Trigger training or reprocessing jobs

## Admin User

Admin users can access all regular user functions plus admin tools.

Admin-only client areas include:

* User and role management
* Training material upload
* Training material library
* Correct answer teaching
* Material destination path editing
* RAG and training status
* Model or system settings

Admin navigation must be hidden from users without permission, but backend API permission checks remain the real security boundary.

---

# Admin Client

## Training Material Sources

Admins can add library resources and training materials from multiple
sources. Uploading a file is one supported source, but it must not be the only
way to provide material.

The material source interface should support:

* Drag-and-drop upload
* File picker
* Existing server/local paths
* Internal wiki URLs
* Git repository URLs, such as GitLab-hosted documentation
* Other configured organization knowledge sources
* Multiple files
* Upload progress
* Validation errors
* Processing status
* Material type detection
* Source location entry
* Destination path selection

Supported material examples:

* PDF
* DOCX
* TXT
* Markdown
* CSV
* XLSX
* PPTX
* Images
* Audio
* Wiki pages
* Git-hosted Markdown or documentation

## Material Library

Admins can inspect uploaded material.

The material library should show:

* File name
* File type
* Source type
* Source location
* Upload time
* Uploaded by
* Processing status
* Destination path
* RAG availability
* Training availability
* Reprocess action
* Delete action

## Material Source And Destination Editing

Admins can edit where material comes from and where it is sent for Whisdom
processing.

The source location represents the original material location. It may be an
uploaded file, backend/local path, internal wiki URL, GitLab URL, or another
configured organization source.

The destination path represents the internal model training or knowledge
processing destination used by Whisdom after the source material is collected.

Destination path examples:

```text
/training/company-policy/
/training/customer-support/
/training/product-manuals/
/rag/sop/
/rag/internal-docs/
C:\Whisdom\training\product-manuals\
```

Source location examples:

```text
/mnt/company/docs/policy/
https://wiki.company.local/hr/policy
https://gitlab.company.local/docs/support-handbook
```

The client should validate destination paths and source locations before saving.

Destination path validation rules:

* Path is required.
* Path must be absolute: start with `/` on POSIX systems, a drive prefix such
  as `C:\` on Windows, or a UNC prefix such as `\\server\share`.
* Path cannot contain `..`.
* Path should use clear domain names.

Source location validation rules:

* Source location is required unless the material is provided by direct upload.
* Local/backend paths must block traversal.
* URLs must use an allowed scheme, such as `https://` or an explicitly
  configured internal scheme.
* External sources must be accepted only when the organization has configured
  the required connector, allowlist, and access permissions.
* Path changes must be audit logged.

## Teach Correct Answer

Admins can teach the language model the correct answer when an AI response is wrong.

The correction interface should allow an admin to record:

* Original user question
* Original AI answer
* Correct answer
* Reason or note
* Related material or source
* Whether the correction is used for RAG, evaluation, training, or all

Example correction flow:

```text
User asks a question
    ↓
AI gives an incorrect answer
    ↓
Admin opens correction panel
    ↓
Admin writes the correct answer
    ↓
System stores correction data
    ↓
Correction becomes available for RAG, evaluation, or training
```

The correction action may appear inside a conversation message only for admins.

---

# Recommended Client Structure

```text
client/
├── src/
│   ├── components/
│   ├── hooks/
│   ├── layouts/
│   │   ├── AppLayout/
│   │   └── AuthLayout/
│   ├── locales/
│   │   ├── i18n.ts
│   │   ├── languages.ts
│   │   └── key/
│   │       ├── Global/
│   │       ├── Login/
│   │       ├── Conversation/
│   │       └── Admin/
│   ├── requests/
│   │   ├── core/
│   │   ├── auth/
│   │   ├── conversations/
│   │   ├── materials/
│   │   ├── corrections/
│   │   ├── users/
│   │   └── system/
│   ├── store/
│   ├── theme/
│   └── views/
│       ├── Login/
│       ├── Conversation/
│       ├── Materials/
│       ├── Corrections/
│       ├── Settings/
│       └── index.tsx
```

---

# Theme And Branding (ODM)

Whisdom follows the same ODM (white-label build) pattern as the NexGestion
project: everything a rebrand needs to change — the product name, colors, and
branding images — lives outside `client/`, in a repository-level `odm/`
directory, so a customer-specific build can replace it without touching
component or stylesheet code.

```text
odm/
├── theme.json                 # Named color palette
├── branding.json              # Product name
└── img/
    ├── favicon.svg             # Browser tab icon
    └── login-logo.svg          # Login card logo
```

`client/vite.config.ts` and `client/tsconfig.app.json` both map `@odm/*` to
`../odm/*`, so any client file can import branding directly:
`import theme from "@odm/theme.json"`, `import logoUrl from
"@odm/img/login-logo.svg?url"`.

## Colors

`theme.json` has a `name` (a business-neutral palette identifier, e.g.
`"whisdom-default"`) and a `colors` map of semantic tokens:

```text
bg, bgSubtle, bgSidebar, bgHover, border,
text, textMuted,
primary, primaryHover, primarySoft, primaryContrast,
danger, dangerBg,
success, successBg,
warning, warningBg
```

`client/src/theme/index.ts` reads `@odm/theme.json` and, before the app
renders, sets one `--color-<kebab-case-token>` CSS custom property per entry
on the document root (`primaryHover` → `--color-primary-hover`) — the same
approach NexGestion's `NexColor` provider uses, adapted to Whisdom's simpler
single-palette client (no in-app theme switching yet).
`client/src/theme/tokens.css` never hardcodes a `--color-*` value; it only
defines non-brand tokens (`--radius-*`, `--space-*`, `--font-sans`,
`--sidebar-width`, `--topbar-height`) and global element styles.

Guidelines:

* All colors must be defined in `odm/theme.json` and consumed as
  `var(--color-*)`. Literal hex/rgb color values are forbidden in CSS.
* Add a new semantic token to `theme.json` instead of reusing an existing
  one for an unrelated purpose or reaching for a literal value in a view.
* React/canvas code that needs a color value in JS rather than CSS should
  call `getThemeColor()` from `client/src/theme`, not import the JSON
  directly.

## Product Name

`branding.json` has one field, `productName` (e.g. `"Whisdom"`). It is the
one place the product's name is spelled out anywhere in the client —
`index.html` has no `<title>`, and no locale file hardcodes the name.

`client/src/theme/index.ts` reads `@odm/branding.json` and, in the same pass
that applies colors, sets `document.title` and exports `productName`. Views
that need the name in visible text import it from `client/src/theme` and
pass it as an i18next interpolation value: `t("appName", { productName })`.
Locale strings that embed the name use a `{{productName}}` placeholder
(e.g. Login's `title: "Sign in to {{productName}}"`) instead of the literal
word, so every language stays correct under a rebrand.

## Branding Images

| File | Required format | Usage |
| --- | --- | --- |
| `favicon.svg` | SVG | Browser tab icon; injected via `<link>` from `client/src/main.tsx`, not declared in `index.html`, so an ODM build only replaces the file |
| `login-logo.svg` | SVG | Logo shown above the login form (`client/src/views/Login`) |

ODM customization must preserve these filenames so the client can replace
assets without a code change.

## Build-Time Scope

Like NexGestion, this is a **build-time** customization point for v1: an ODM
build replaces `odm/theme.json`, `odm/branding.json`, and `odm/img/*`, then
rebuilds the client.
Admin-editable branding served and applied at runtime (so a change is visible
without a rebuild) is a possible later enhancement, not part of the initial
scope.

---

# Views

## Login

Unauthenticated users start at login.

The login view should support:

* Username or email
* Password
* Error state
* Loading state
* Language selector

## Conversation

This is the main application view.

Route:

```text
/chat
/chat/:conversationId
```

The conversation view owns:

* Recent conversation sidebar
* Current message thread
* Message composer
* Source reference display
* Admin-only correction action on AI messages

## Materials

Admin-only.

Route:

```text
/admin/materials
```

The materials view owns:

* Upload panel
* Material table or list
* Processing status
* Destination path editor
* Delete and reprocess actions

## Corrections

Admin-only.

Route:

```text
/admin/corrections
```

The corrections view owns:

* Correction list
* Create correction form
* Edit correction form
* Usage target selection
* Review status

## Settings

Admin-only, except for personal profile settings if needed.

Route:

```text
/settings
```

The settings view owns:

* User management
* Role management
* Permission management
* System configuration
* Model configuration

---

# Requests

Request modules should centralize API access.

Recommended modules:

```text
requests/auth
requests/conversations
requests/materials
requests/corrections
requests/users
requests/roles
requests/system
requests/core
```

Guidelines:

* Views should call typed request functions.
* Dev-mode client behavior belongs in request modules or auth providers, guarded by `process.env.NODE_ENV !== "production"`.
* Token refresh and request errors belong in `requests/core`.
* Uploads should use `FormData`.
* Conversation APIs should support streaming or polling when needed.
* Admin APIs must return permission errors clearly.

---

# Locales

Whisdom should use locale files from the start.

Recommended languages:

* English
* Traditional Chinese
* Japanese

Recommended key groups:

```text
locales/key/Global
locales/key/Login
locales/key/Conversation
locales/key/Admin
locales/key/Materials
locales/key/Corrections
locales/key/Settings
```

All visible client text should come from translation keys, including:

* Navigation labels
* Buttons
* Placeholders
* Empty states
* Error messages
* Accessibility labels
* Document titles

---

# Responsive Layout

The client must support mobile and PC.

## Desktop

Desktop layout should use:

* Persistent sidebar
* Recent conversation list
* Large conversation panel
* Admin navigation when allowed

## Mobile

Mobile layout should use:

* Top bar
* Navigation drawer
* Full-width conversation view
* Collapsible recent conversation list
* Touch-friendly controls

The app must be usable at 320px width without document-level horizontal scrolling.

---

# Permission Rules

Client permission rules:

* Hide admin navigation from non-admin users.
* Hide correction actions from non-admin users.
* Hide material upload and destination path editing from non-admin users.
* Disable actions while permissions or session state are loading.
* Show a clear unauthorized page if a user opens an admin route directly.

Backend permission rules:

* Every admin API must validate permissions.
* Frontend checks are not security boundaries.
* Permission failures should return consistent API errors.

---

# First Client Build Order

1. Login view
2. Auth provider and protected route
3. App layout with responsive navigation
4. Conversation view
5. Recent conversation sidebar
6. Conversation request module
7. Admin-only materials view
8. Admin-only correction flow
9. Destination path editor
10. Locale keys for all visible text
