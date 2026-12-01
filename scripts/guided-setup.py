#!/usr/bin/env python3
"""Install a persistent Social MCP service and call its first preview over MCP."""
import argparse
import filecmp
import getpass
import fcntl
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

BUNDLE = Path(__file__).resolve().parents[1]
SUPPORT = Path("/usr/local/share/social-mcp")
CONFIG = Path("/etc/social-mcp")
BIN = Path("/usr/local/bin/social-mcp")
MARKER = "guided-v1"
LOCAL = "http://127.0.0.1:8080"


def run(*args):
    subprocess.run(args, check=True)


def options():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--defaults", action="store_true", help="Use local defaults without prompting")
    parser.add_argument("--origin", help="External HTTPS origin for provider callbacks and media")
    parser.add_argument("--whatsapp", action="store_true", help="Set up the local WAHA gateway")
    parser.add_argument("--whatsapp-chat", help="Optional exact WhatsApp test chat ID")
    parser.add_argument("--instagram-id", help="Professional Instagram account ID")
    parser.add_argument("--linkedin-author", help="LinkedIn member or organization URN")
    parser.add_argument("--x-id", help="X user ID")
    args = parser.parse_args()
    interactive = not any(vars(args).values()) and not (CONFIG / MARKER).is_file()
    args.credentials = {}
    if interactive:
        if not sys.stdin.isatty():
            parser.error("use --defaults for a non-interactive local installation")
        print("Press Enter through the prompts for a private server and your first read-only preview.")
        args.origin = input("Public HTTPS origin for OAuth, if you already have one: ").strip()
        args.whatsapp = input("Install WhatsApp with Docker and phone QR pairing? [y/N] ").strip().lower() in ("y", "yes")
        if args.whatsapp:
            args.whatsapp_chat = input("Exact WhatsApp test chat ID, if known: ").strip()
        args.instagram_id = input("Instagram professional account ID, if available: ").strip()
        args.linkedin_author = input("LinkedIn author URN, if available: ").strip()
        args.x_id = input("X user ID, if available: ").strip()
        for selected, label, client_key, secret_key in (
            (args.instagram_id, "Instagram", "META_APP_ID", "META_APP_SECRET"),
            (args.linkedin_author, "LinkedIn", "LINKEDIN_CLIENT_ID", "LINKEDIN_CLIENT_SECRET"),
            (args.x_id, "X", "X_CLIENT_ID", "X_CLIENT_SECRET"),
        ):
            if selected:
                app_id = input(f"{label} OAuth app/client ID (Enter to connect later): ").strip()
                if app_id:
                    args.credentials[client_key] = app_id
                    args.credentials[secret_key] = getpass.getpass(f"{label} app secret: ")
                    if label == "Instagram":
                        args.credentials["META_LOGIN_CONFIG_ID"] = input("Facebook Login for Business configuration ID, if used: ").strip()
    return args


def configure(args):
    # Build and validate in a private sibling directory. A failed input leaves /etc untouched.
    with tempfile.TemporaryDirectory(dir=CONFIG.parent) as scratch:
        staged = Path(scratch) / "settings"
        command = [sys.executable, BUNDLE / "scripts/init-config.py", "--include-sample",
                   "--origin", args.origin or "https://localhost", "--output", staged]
        if args.whatsapp:
            command.append("--whatsapp")
        for key in ("instagram_id", "linkedin_author", "x_id", "whatsapp_chat"):
            if value := getattr(args, key):
                command.extend(["--" + key.replace("_", "-"), value])
        run(*command)
        if args.credentials:
            env = staged / "env"
            updated = []
            for line in env.read_text().splitlines():
                key = line.partition("=")[0]
                if key in args.credentials:
                    value = args.credentials[key]
                    if any(c in value for c in ("'", "\r", "\n", "\0")):
                        raise SystemExit("App credentials must be single-line values without single quotes.")
                    line = f"{key}='{value}'"
                updated.append(line)
            env.write_text("\n".join(updated) + "\n")
        run("bash", "-c", 'set -ea; . "$1"; exec "$2" check-config', "_",
            staged / "env", BUNDLE / "bin/social-mcp")
        (staged / MARKER).touch(mode=0o600)
        staged.rename(CONFIG)


def write_profile():
    token = next(line.split("=", 1)[1] for line in (CONFIG / "env").read_text().splitlines()
                 if line.startswith("SOCIAL_AGENT_TOKEN="))
    profile = {"mcpServers": {"social-mcp": {"type": "http", "url": LOCAL + "/mcp",
               "headers": {"Authorization": "Bearer " + token}}}}
    with tempfile.NamedTemporaryFile(mode="w", dir=CONFIG, delete=False) as file:
        json.dump(profile, file, indent=2)
        file.write("\n")
    os.replace(file.name, CONFIG / "client.json")


def ready():
    for _ in range(30):
        try:
            with urllib.request.urlopen(LOCAL + "/readyz", timeout=1) as r:
                if json.load(r).get("ready"):
                    return
        except (OSError, urllib.error.URLError):
            pass
        time.sleep(0.4)
    raise SystemExit("Service did not become ready. Inspect journalctl -u social-mcp and rerun setup.")


def main():
    args = options()
    if os.geteuid() or not Path("/run/systemd/system").is_dir():
        raise SystemExit("Run on a Linux host with systemd as PID 1 and root installation privileges.")
    os.umask(0o077)
    with open("/run/lock/social-mcp-setup.lock", "a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        managed = (CONFIG / MARKER).is_file()
        if not managed and any(p.exists() for p in (CONFIG, BIN, SUPPORT, Path("/var/lib/social-mcp/social.db"))):
            raise SystemExit("Found an existing installation. Use its update procedure in docs/deployment.md.")
        if managed and any((args.origin, args.whatsapp, args.whatsapp_chat, args.instagram_id, args.linkedin_author, args.x_id)):
            raise SystemExit("Existing guided configuration retained. Edit /etc/social-mcp/env to add accounts.")
        if BIN.exists() and not filecmp.cmp(BIN, BUNDLE / "bin/social-mcp", shallow=False):
            raise SystemExit("Installed binary differs from this release. Use scripts/update.sh.")
        whatsapp = args.whatsapp or (CONFIG / "waha.env").exists()
        if whatsapp:
            for cmd in ("docker", "curl", "iptables"):
                if not shutil.which(cmd):
                    raise SystemExit(f"WhatsApp requires {cmd}. See docs/integrations.md and rerun setup.")
            run("docker", "info", "--format", "{{.ServerVersion}}")
        if not managed:
            with socket.socket() as check:
                try:
                    check.bind(("127.0.0.1", 8080))
                except OSError:
                    raise SystemExit("Loopback port 8080 is in use. Free it or follow the manual deployment guide.")
            configure(args)
        if not SUPPORT.exists():
            SUPPORT.parent.mkdir(parents=True, exist_ok=True)
            with tempfile.TemporaryDirectory(dir=SUPPORT.parent) as scratch:
                staged = Path(scratch) / "bundle"
                shutil.copytree(BUNDLE, staged, ignore=shutil.ignore_patterns("bin", ".git", "__pycache__"))
                staged.rename(SUPPORT)
        write_profile()
        run("bash", SUPPORT / "scripts/install.sh", BUNDLE / "bin/social-mcp")
        if whatsapp:
            existing = subprocess.run(["docker", "container", "inspect", "social-waha"],
                                      stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0
            if not existing:
                run("bash", SUPPORT / "scripts/install-waha.sh")
            elif not Path("/etc/systemd/system/social-mcp.service.d/waha.conf").is_file():
                raise SystemExit("A social-waha container already exists. Review it before linking this service.")
        run("systemctl", "enable", "--now", "social-mcp.service", "social-mcp-backup.timer")
        ready()
        run(BIN, "preview")
        print("Read-only preview complete. The service and backup timer are enabled.")
        print("Private MCP client profile: /etc/social-mcp/client.json")
        print("Connect accounts and open the profile in MCP Inspector: /usr/local/share/social-mcp/docs/guided-setup.md")


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as error:
        sys.exit(f"Setup step failed ({error.returncode}). Correct the issue and rerun setup without provider options.")
