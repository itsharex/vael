#!/usr/bin/env python3
"""Package repository plugins and generate the Vael plugin-store index."""

from __future__ import annotations

import hashlib
import json
import os
import re
import sys
import zipfile
from pathlib import Path


def main() -> None:
    repo = Path(sys.argv[1] if len(sys.argv) > 1 else ".").resolve()
    output = Path(sys.argv[2] if len(sys.argv) > 2 else "dist/plugins").resolve()
    release_base = os.environ.get("PLUGIN_RELEASE_BASE", "").rstrip("/")
    if not release_base:
        raise SystemExit("PLUGIN_RELEASE_BASE must point to this repository's GitHub releases")

    source = repo / "plugins"
    output.mkdir(parents=True, exist_ok=True)
    entries = []
    releases = []
    ids = set()
    categories = {"language-servers", "debuggers", "themes", "icon-themes", "languages", "commands"}

    manifests = sorted(source.rglob("plugin.json"))
    for manifest_path in manifests:
        folder = manifest_path.parent
        relative = manifest_path.relative_to(source)
        if len(relative.parts) != 3 or relative.parts[0] not in categories:
            raise SystemExit(f"{manifest_path}: expected plugins/<category>/<plugin>/plugin.json")
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        plugin_id = manifest.get("name", "")
        version = manifest.get("version", "")
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]*", plugin_id):
            raise SystemExit(f"{manifest_path}: name must contain only letters, digits, '.', '_' or '-'")
        normalized_id = plugin_id.casefold()
        if normalized_id in ids:
            raise SystemExit(f"duplicate plugin ID: {plugin_id}")
        ids.add(normalized_id)
        if not isinstance(version, str) or not re.fullmatch(r"[0-9A-Za-z][0-9A-Za-z.+_-]*", version):
            raise SystemExit(f"{manifest_path}: version must be a non-empty release-safe value")

        asset_name = f"{plugin_id}-{version}.zip"
        asset_path = output / asset_name
        with zipfile.ZipFile(asset_path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
            for path in sorted(folder.rglob("*")):
                if path.is_symlink():
                    raise SystemExit(f"plugin packages cannot contain symlinks: {path}")
                if path.is_file():
                    archive.write(path, path.relative_to(folder).as_posix())

        digest = hashlib.sha256(asset_path.read_bytes()).hexdigest()
        tag = f"plugin-{plugin_id}-v{version}"
        entries.append(
            {
                "id": plugin_id,
                "name": manifest.get("displayName") or manifest.get("name"),
                "version": version,
                "description": manifest.get("description", ""),
                "url": f"{release_base}/download/{tag}/{asset_name}",
                "sha256": digest,
                "runtime": manifest.get("runtime", ""),
            }
        )
        releases.append(f"{tag}\t{asset_name}\t{plugin_id} {version}")

    (output / "plugins.json").write_text(
        json.dumps({"plugins": entries}, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    (output / "releases.tsv").write_text("\n".join(releases) + ("\n" if releases else ""), encoding="utf-8")


if __name__ == "__main__":
    main()
