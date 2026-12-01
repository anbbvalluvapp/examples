# AnBB valluvapp — Example Tenant Hooks (`example`)

This repository provides reference out-of-process **tenant hook implementations**, tenant onboarding configurations, localized resource bundles, per-tenant logging overlays, and custom UI themes for **AnBB valluvapp** (`https://github.com/anbbvalluvapp`).

Each tenant binary compiles strictly against the sibling [shared](https://github.com/anbbvalluvapp/shared) repository (`valluvapp/shared` and `valluvapp/dmodels`) with **zero core server dependencies**, and communicates with the central server (`vapps`) over Unix domain sockets (with TCP/stdio fallbacks).

## 📂 Repository Layout

```text
example/
├── ayush/       # Healthcare Payer tenant (ayush.go, go.mod, ayush.json, logging.json, theme.css, resources/)
├── kural/       # Healthcare Payer OIDC SSO sample tenant config (kural.json, no custom Go hooks)
├── nalam/       # Healthcare Provider tenant (nalam.go, go.mod, nalam.json, logging.json, theme.css, resources/)
├── selvam/      # Retail Banking tenant (selvam.go, go.mod, selvam.json, logging.json, theme.css, resources/)
└── buildt.sh    # Builds one or all tenant hook executables and stages deployment assets
```

## 🛠 Workspace Setup

### Option 1: Tenant-Only Checkout (No `valluvapp` Required)

Tenant hook binaries compile strictly against `shared`—you do **not** need the core `valluvapp` repository to develop or build tenant hooks:

```bash
mkdir <folder> && cd <folder>
git clone https://github.com/anbbvalluvapp/shared.git
git clone https://github.com/anbbvalluvapp/example.git
cd example && ./buildt.sh all
```

Compiled binaries and assets are staged under `../runtime/tenants/<mnemonic>/` (override with `DEPLOY_DIR=<path>`).

### Option 2: Full 3-Repository Workspace (with `valluvapp`)

Clone all three repositories side-by-side into a single parent `<folder>/`:

```bash
mkdir <folder> && cd <folder>
git clone https://github.com/anbbvalluvapp/valluvapp.git
cd valluvapp && ./setup.sh
```

Or clone manually:

```bash
mkdir <folder> && cd <folder>
git clone https://github.com/anbbvalluvapp/shared.git
git clone https://github.com/anbbvalluvapp/valluvapp.git
git clone https://github.com/anbbvalluvapp/example.git
```

## 🔨 Building Tenant Hooks

> [!IMPORTANT]
> **Strict Go Version Parity:** Tenant hook binaries and the central server (`vapps`) must be compiled with the **exact same Go version down to the minor and patch release**.

From `<folder>/example`:

```bash
# Build all example tenant hooks (Linux & Darwin, amd64 & arm64):
./buildt.sh all

# Or build a single tenant:
./buildt.sh ayush
```

By default, `./buildt.sh` stages compiled binaries (`<mnemonic>.<os>.<arch>`), `logging.json`, `theme.css`, and `batch/{incoming,processing,finished,failed}` into `../runtime/tenants/<mnemonic>/` (override with `DEPLOY_DIR=/path/to/tenants`).

When running `./vapp.sh build server` or `./vapp.sh build all` from `<folder>/valluvapp`, `../example/buildt.sh all` is invoked automatically.

### Onboarding a Tenant

Use `managetenant` from `<folder>/valluvapp` pointing to the tenant's JSON config:

```bash
./vapp.sh <sysid> run managetenant -action add-tenant -mnemonic ayush -name "Ayurarogyaishwaryadam P Ltd" -config ../../example/ayush/ayush.json -meta "{\"Domicile\":\"IN\"}" -firstName Admin -lastName User -email admin@example.com -primaryPhone 9999999999
```

For full documentation, see the main [valluvapp README](https://github.com/anbbvalluvapp/valluvapp#readme).

## 📄 License

Licensed under the **Apache License, Version 2.0** (`Apache-2.0`). See [LICENSE](LICENSE) and [NOTICE](NOTICE) for full terms and attribution notices.

---
© 2026 AnBB (Āṅgirasa, Bārhaspatya, Bhāradvāja) — https://github.com/anbbvalluvapp
