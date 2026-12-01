#!/usr/bin/env python3
"""Create first-install configuration for the selected provider accounts."""
import argparse
import base64
import json
import os
from pathlib import Path
import platform
import re
import secrets

PROJECT = Path(__file__).resolve().parents[1]


def render(template, settings):
    lines = []
    for line in template.read_text().splitlines():
        key, sep, _ = line.partition("=")
        if sep and key in settings:
            line = f"{key}={settings.pop(key)}"
        lines.append(line)
    if settings:
        raise ValueError(f"missing template keys: {', '.join(settings)}")
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--origin", required=True, help="Public HTTPS origin for OAuth and signed media")
    parser.add_argument("--output", required=True, type=Path, help="New directory for private env files")
    parser.add_argument("--whatsapp", action="store_true", help="Configure the default WAHA session")
    parser.add_argument("--whatsapp-chat", help="Allow this exact chat for the read-only agent")
    parser.add_argument("--instagram-id", help="Numeric professional account ID")
    parser.add_argument("--linkedin-author", help="Organization or person URN")
    parser.add_argument("--x-id", help="Numeric X user ID")
    parser.add_argument("--include-sample", action="store_true", help="Include the guided read-only preview target")
    args = parser.parse_args()
    origin = args.origin.rstrip("/")
    label = r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?"
    if not re.fullmatch(rf"https://{label}(?:[.]{label})*(?::443)?", origin):
        parser.error("--origin needs an HTTPS hostname, optionally on port 443")
    accounts = []
    if args.whatsapp:
        accounts.append(dict(id="wa", platform="whatsapp", session="default"))
    for kind, remote, pattern in [
        ("instagram", args.instagram_id, r"[0-9]+"),
        ("linkedin", args.linkedin_author, r"urn:li:(person:[A-Za-z0-9_-]+|organization:[0-9]+)"),
        ("x", args.x_id, r"[0-9]+"),
    ]:
        if remote is not None:
            if not re.fullmatch(pattern, remote):
                parser.error(f"invalid {kind} account identifier")
            accounts.append(dict(id=kind, platform=kind, remote_id=remote))
    if args.include_sample:
        accounts.append(dict(id="sample-linkedin", name="Local preview example", platform="linkedin",
                             remote_id="urn:li:person:preview-only"))
    if not accounts:
        parser.error("select at least one provider")
    scope = {account["id"]: [] for account in accounts}
    if args.whatsapp_chat:
        if not args.whatsapp or not re.fullmatch(r"[0-9]+(?:-[0-9]+)?@(?:c\.us|g\.us|lid)", args.whatsapp_chat):
            parser.error("--whatsapp-chat needs --whatsapp and an exact chat ID")
        scope["wa"] = [args.whatsapp_chat]
    clients = [
        dict(id="operator", token_env="SOCIAL_OPERATOR_TOKEN", admin=True, publish=False,
             accounts={k: [] for k in scope if k != "sample-linkedin"}),
        dict(id="marketing-agent", token_env="SOCIAL_AGENT_TOKEN", publish=False, accounts=scope),
    ]

    def json_setting(value):
        return "'" + json.dumps(value, separators=(",", ":")) + "'"

    waha_key = secrets.token_hex(32) if args.whatsapp else ""
    files = {"env": render(PROJECT / ".env.example", {
        "PUBLIC_BASE_URL": origin,
        "CREDENTIAL_ENCRYPTION_KEY": base64.b64encode(secrets.token_bytes(32)).decode(),
        "SOCIAL_OPERATOR_TOKEN": secrets.token_hex(32),
        "SOCIAL_AGENT_TOKEN": secrets.token_hex(32),
        "SOCIAL_ACCOUNTS": json_setting(accounts),
        "SOCIAL_CLIENTS": json_setting(clients),
        "WAHA_API_KEY": waha_key,
    })}
    if args.whatsapp:
        settings = {"WAHA_API_KEY": waha_key, "WAHA_DASHBOARD_PASSWORD": secrets.token_hex(32)}
        template = PROJECT / "deployments/waha.env.example"
        if platform.machine().lower() in ("aarch64", "arm64"):
            image = next(line.split("=", 1)[1] for line in template.read_text().splitlines() if line.startswith("WAHA_IMAGE="))
            settings["WAHA_IMAGE"] = image.replace(":latest-", ":arm-")
        files["waha.env"] = render(template, settings)

    # Reserve a new directory before writing. Reruns cannot rotate existing keys.
    os.umask(0o077)
    try:
        args.output.mkdir(mode=0o700)
    except FileExistsError:
        parser.exit(1, f"{args.output} already exists; choose a new directory or edit the existing config.\n")
    created = []
    try:
        for name, content in files.items():
            path = args.output / name
            with path.open("x", encoding="utf-8") as file:
                created.append(path)
                file.write(content)
    except OSError:
        for path in created:
            path.unlink()
        args.output.rmdir()
        raise
    print(f"Created {', '.join(files)} in {args.output}. Publishing is disabled for both clients.")


if __name__ == "__main__":
    main()
