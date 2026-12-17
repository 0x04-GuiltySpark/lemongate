#!/usr/bin/env python3
"""Install an already verified local CA and per-user client TLS settings (Python 3.9+)."""
import argparse
import base64
import binascii
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import ssl
import stat
import subprocess
import sys
import tempfile

MAX_CERT = 65536
CLIENTS = {
    "pi": ("pi",), "opencode": ("opencode",), "dsh": ("dsh",),
    "hermes": ("hermes",), "openclaw": ("openclaw",),
    "paperclip": ("paperclipai", "paperclip"),
}
BEGIN = "# >>> LemonGate CA bundle >>>"
END = "# <<< LemonGate CA bundle <<<"
PEM = re.compile(rb"-----BEGIN CERTIFICATE-----\s+([A-Za-z0-9+/=\s]+)-----END CERTIFICATE-----\s*")


def certificate(data):
    match = PEM.fullmatch(data.strip())
    if not match or len(data) > MAX_CERT:
        raise ValueError("Expected one PEM certificate without private keys or extra data")
    try:
        der = base64.b64decode(re.sub(rb"\s", b"", match[1]), validate=True)
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        context.load_verify_locations(cadata=data.decode("ascii"))
        if der not in context.get_ca_certs(binary_form=True):
            raise ValueError("Certificate is not a CA root")
    except (ValueError, binascii.Error, ssl.SSLError, UnicodeError) as error:
        raise ValueError("Invalid public certificate") from error
    return der


def managed_block(text, content):
    lines = text.splitlines(keepends=True)
    starts = [i for i, line in enumerate(lines) if line.rstrip("\r\n") == BEGIN]
    ends = [i for i, line in enumerate(lines) if line.rstrip("\r\n") == END]
    if len(starts) != len(ends) or any(a >= b for a, b in zip(starts, ends)) or any(ends[i] >= starts[i + 1] for i in range(len(starts) - 1)):
        raise ValueError("Unmatched LemonGate managed markers; fix them before rerunning")
    # Collapse any duplicated managed sections while retaining all other lines.
    for a, b in reversed(list(zip(starts, ends))):
        del lines[a:b + 1]
    remaining = "".join(lines)
    if remaining and not remaining.endswith("\n"):
        remaining += "\n"
    return remaining + BEGIN + "\n" + content + "\n" + END + "\n"


def read_existing(path):
    if path.is_symlink():
        raise ValueError(f"Refusing to replace a symbolic link: {path}")
    if not path.exists():
        return None, 0o600
    info = path.stat()
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid():
        raise ValueError(f"Expected a regular file owned by your user: {path}")
    return path.read_bytes(), stat.S_IMODE(info.st_mode)


def atomic_write(path, data, mode):
    descriptor, temporary = tempfile.mkstemp(prefix=".lemongate-", dir=path.parent)
    try:
        with os.fdopen(descriptor, "wb") as output:
            os.fchmod(output.fileno(), mode)
            output.write(data)
            output.flush()
            os.fsync(output.fileno())
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def install(home, client, source):
    source = source.expanduser().absolute()
    if not source.is_file():
        raise ValueError("Choose the local CA certificate downloaded and verified in step 1")
    with source.open("rb") as input_file:
        data = input_file.read(MAX_CERT + 1)
    der = certificate(data)  # File/CA validation, not a second authenticity check.
    directory = home / ".config" / "certs"
    if directory.is_symlink() or (home / ".config").is_symlink():
        raise ValueError("Configure a real ~/.config/certs directory before running setup")
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    with (directory / ".lemongate-setup.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        roots = {}
        matching = None
        for existing in sorted(directory.iterdir()):
            if existing.name == "ca-bundle.pem" or existing.suffix.lower() not in (".crt", ".pem", ".cer"):
                continue
            previous, _ = read_existing(existing)
            try:
                existing_der = certificate(previous)
            except ValueError as error:
                raise ValueError(f"Invalid CA file {existing.name}: {error}") from error
            roots[existing.name] = previous.rstrip() + b"\n"
            if existing_der == der and (matching is None or existing == source):
                matching = existing
        updates = {}
        if matching is not None:
            root = matching
        else:
            base = re.sub(r"[^A-Za-z0-9._-]", "-", source.stem).strip(".-")[:96] or "lemongate"
            if base.endswith("-root"):
                base = base[:-5]
            name = base + "-root.crt"
            if name in roots:
                suffix = hashlib.sha256(der).hexdigest()[:12]
                name = f"{base}-{suffix}-root.crt"
                counter = 1
                while name in roots:
                    name = f"{base}-{suffix}-{counter}-root.crt"
                    counter += 1
            root = directory / name
            roots[name] = data.strip() + b"\n"
            updates[root] = (roots[name], 0o644)
        bundle = directory / "ca-bundle.pem"
        updates[bundle] = (b"".join(roots[key] for key in sorted(roots)), 0o644)
        export = 'export NODE_EXTRA_CA_CERTS="$HOME/.config/certs/ca-bundle.pem"'
        for file in (home / ".profile", home / ".bashrc"):
            previous, mode = read_existing(file)
            text = "" if previous is None else previous.decode("utf-8")
            updates[file] = (managed_block(text, export).encode(), mode)
        if client == "paperclip":
            file = home / "paperclip.env"
            previous, mode = read_existing(file)
            text = "" if previous is None else previous.decode("utf-8")
            setting = "NODE_EXTRA_CA_CERTS=" + shlex.quote(str(bundle))
            updates[file] = (managed_block(text, setting).encode(), mode)
        originals = {path: read_existing(path) for path in updates}
        changed = [path for path, (content, _) in updates.items() if originals[path][0] != content]
        written = []
        try:
            for path in changed:
                previous, _ = originals[path]
                if previous is not None:
                    save_backup(path, previous)
                atomic_write(path, *updates[path])
                written.append(path)
        except OSError:
            for path in reversed(written):
                previous, mode = originals[path]
                if previous is None:
                    path.unlink()
                else:
                    atomic_write(path, previous, mode)
            raise
    return root, bundle, changed


def save_backup(path, data):
    backup = path.with_name(path.name + ".lemongate-backup")
    if not backup.exists():
        with backup.open("xb") as output:
            os.fchmod(output.fileno(), 0o600)
            output.write(data)


def hermes_command(executable, *args):
    result = subprocess.run([executable, "config", *args], capture_output=True, text=True, timeout=20)
    if result.returncode != 0:
        # Native diagnostics can include private config; never echo them.
        raise ValueError("Hermes config CLI could not update TLS; use its configuration UI or a compatible CLI version")
    return result.stdout.strip()


def configure_hermes(executable, bundle):
    def get(key):
        output = hermes_command(executable, "get", key, "--json")
        try:
            return json.loads(output)
        except json.JSONDecodeError as error:
            raise ValueError("Hermes config get must support JSON output; configure TLS in its UI instead") from error

    # Use Hermes' own parser/writer rather than guessing at YAML formatting.
    collection = "custom_providers"
    try:
        entries = get(collection)
    except ValueError:
        entries = None
    if isinstance(entries, list):
        matches = [(str(i), entry) for i, entry in enumerate(entries)
                   if isinstance(entry, dict) and entry.get("name") == "lemonade"]
    else:
        matches = []
    if not matches:
        collection = "providers"
        try:
            entries = get(collection)
        except ValueError as error:
            raise ValueError("Create a lemonade provider with hermes model, then rerun setup") from error
        if isinstance(entries, dict) and isinstance(entries.get("lemonade"), dict):
            matches = [("lemonade", entries["lemonade"])]
    if len(matches) != 1:
        raise ValueError("Create one provider named lemonade with hermes model, then rerun setup")
    selector, _ = matches[0]
    prefix = collection + "." + selector
    # A working indexed read is required before using native indexed setters.
    if collection == "custom_providers" and get(prefix + ".name") != "lemonade":
        raise ValueError("This Hermes CLI cannot address the existing provider safely; use its UI")
    path = Path(hermes_command(executable, "path"))
    if not path.is_absolute():
        raise ValueError("Hermes config path did not return an absolute file path")
    original, mode = read_existing(path)
    if original is None:
        raise ValueError("Complete Hermes provider setup first")
    target = entries[int(selector)] if isinstance(entries, list) else entries[selector]
    wanted = json.loads(json.dumps(entries))
    expected_target = wanted[int(selector)] if isinstance(wanted, list) else wanted[selector]
    expected_target.update(ssl_ca_cert=str(bundle), ssl_verify=True)
    if target.get("ssl_ca_cert") == str(bundle) and target.get("ssl_verify") is True:
        return
    save_backup(path, original)
    try:
        hermes_command(executable, "set", prefix + ".ssl_ca_cert", str(bundle))
        hermes_command(executable, "set", prefix + ".ssl_verify", "true")
        if get(collection) != wanted:
            raise ValueError("Hermes changed settings beyond the requested TLS fields")
    except (OSError, ValueError, subprocess.TimeoutExpired):
        atomic_write(path, original, mode)
        raise


def configure_client(client, bundle):
    executable = next((found for name in CLIENTS[client] if (found := shutil.which(name))), None)
    if client == "hermes":
        if executable is None:
            raise ValueError("Hermes is not on PATH; complete its setup, then rerun to configure its TLS fields")
        configure_hermes(executable, bundle)
        return "Hermes lemonade provider now uses the bundle with TLS verification enabled."
    if client == "paperclip":
        return "Paperclip TLS setting saved in ~/paperclip.env. Load this file in its launcher or service."
    installed = executable if executable else client + " (not currently on PATH)"
    return f"TLS launch environment configured for {installed} through NODE_EXTRA_CA_CERTS."


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", required=True, choices=CLIENTS)
    parser.add_argument("--ca-file", required=True, type=Path, help="Local CA certificate already verified in step 1")
    args = parser.parse_args(argv)
    if os.geteuid() == 0:
        parser.error("Run as the user who runs the harness, without sudo")
    try:
        root, bundle, changed = install(Path.home(), args.client, args.ca_file)
    except (OSError, ValueError, UnicodeError) as error:
        print(f"LemonGate setup: {error}", file=sys.stderr)
        return 1
    print(f"Installed CA: {root}")
    print(f"Bundle: {bundle}")
    print(f"Updated {len(changed)} files." if changed else "Already installed; no trust files changed.")
    try:
        print(configure_client(args.client, bundle))
    except (OSError, ValueError, subprocess.TimeoutExpired) as error:
        print(f"CA installed, but client TLS setup is incomplete: {error}", file=sys.stderr)
        return 2
    print("Load this Bash session with: . ~/.profile")
    print("Restart running clients. Other shells, services and containers need this variable in their own environment.")
    print("Configure provider URLs, model and API keys through the client’s own UI or CLI.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
