# iso-topology for self-hosted Kroki

Build a network handoff from one YAML file. Trace cable **C17** to Access B on the plan, then check the equipment in the isometric view. Both images come from the same saved connections.

![Build 02 connected to port B08](examples/equipment.png)

[Download both handoffs](https://github.com/NexusFox88/kroki-isotopo/releases/download/v0.2.0/wiring-handoff.zip) · [Plan view](examples/plan.png) · [Before the move](examples/before.yaml) · [After the move](examples/office.yaml)

Unzip the download and open `before/index.html` and `after/index.html`. The plan moves C17 from A08 to B08. Both files work offline and include a link to the editable YAML. You only need Docker to regenerate the drawings.

## Run your own build

Use a fresh directory with Docker Compose and a free localhost port 8000. The [Kroki gateway](https://docs.kroki.io/kroki/setup/third-party-companions/) must support companion discovery. The public kroki.io endpoint does not run this renderer.

```sh
git clone --depth 1 --branch main https://github.com/NexusFox88/kroki-isotopo.git
cd kroki-isotopo
export KROKI_TOKEN="$(openssl rand -hex 24)"
export COMPANION_IMAGE=ghcr.io/nexusfox88/kroki-isotopo@sha256:3166aa24fcea0cdb1d243289247a542445ec2967402e7d4aef5a9974a04a1d96
docker compose up -d
docker compose logs -f isotopo
```

The published [v0.2.0 image](https://github.com/NexusFox88/kroki-isotopo/releases/tag/v0.2.0) targets Linux amd64. For a local Linux arm64 build, replace the `COMPANION_IMAGE` line with `export COMPANION_IMAGE=local/isotopo:check` and run `docker build -t "$COMPANION_IMAGE" .` before starting Compose.

Use a Linux kernel with seccomp and [thread synchronization error reporting](https://man7.org/linux/man-pages/man2/seccomp.2.html) (5.7 or later). Before the service registers, a worker checks that opening files and creating sockets both fail. If the check fails, use a supported host. Keep the container security options enabled.

Wait for `registered=true`, then press Ctrl+C to stop following logs. Keep the same shell.

```sh
curl -fsS -H 'Content-Type: text/plain' --data-binary @examples/office.yaml \
  'http://localhost:8000/isotopo/svg?projection=top' -o plan.svg
curl -fsS -H 'Content-Type: text/plain' --data-binary @examples/office.yaml \
  'http://localhost:8000/isotopo/svg?projection=iso' -o equipment.svg
```

Without an override the source canvas controls the projection. The [editable scene](examples/office.yaml) uses iso-topology v0.36.0. Open it locally in [Studio](https://iso-topology.beauty/guides/studio) or change the last connector and rebuild. See the [original network exercise](https://github.com/NexusFox88/iso-topology/tree/v0.36.0/docs/assets/office-network), licensed under Apache-2.0.

## Publish a static handoff

Install MkDocs 1.6.1 in a virtual environment and run `mkdocs build --strict -f examples/mkdocs.yml`. Open `examples/site/index.html` offline. The sheet lists the cable label and both devices above the drawings. Open either SVG at full size, download the YAML, or print the page on landscape A4. Readers need no scripts, renderer or credentials.

For live preview, run `mkdocs serve --dirty -f examples/mkdocs.yml` and open [localhost:8001](http://127.0.0.1:8001/). The gateway stays on port 8000. Save `examples/office.yaml` to refresh the caption, drawings and source download together. Use a strict build for publication.

To replay the move, copy the `examples` directory to a temporary directory. In that copy, replace `office.yaml` with `before.yaml` and build again with `mkdocs build --strict` from the directory containing `mkdocs.yml`. The line above the drawings changes from **C17 · B08, Access B → Build 02** to **C17 · A08, Access A → Build 02**. The [build hook](examples/render.py) reads the label and endpoints of each labeled connection in `nodes.scene` from the same YAML it sends to both renders. Keep the cable and jack ID in the connector label when editing this example.

`python3 verify.py` exercises both views through the real gateway, checks the moved cable, restarts the gateway and stops the companion to check D2 still works. Add `--handoff` to package the verified pages as `wiring-handoff.zip`. Only run it on this disposable stack. Remove the stack with `docker compose down`. The site and sources remain on disk.

## Deployment limits

The gateway uses safe mode and a shared registration token. Use an isolated deployment and keep the token out of source control. Do not relax secure mode on an existing installation. Only the gateway binds a host port. The companion runs unprivileged on an internal network, with a read-only filesystem and two worker slots. The health probe at `/health` reports process health. Check registration via an actual render. A busy name can take a heartbeat TTL to expire after an unclean shutdown.

This endpoint accepts one self-contained YAML scene up to 256 KiB. Use inline geometry. External resources, custom assets, aliases, scripts and animation are unsupported. Static SVG output is checked before it leaves the worker (8 MiB limit). Requests including queue time have a 12 second budget. Errors use Kroki's JSON error envelope. Use trusted input and normal gateway access controls.

Each request runs in a fresh process. The parent sends the scene over stdin and reads SVG from stdout. Only the parent receives the gateway token in its environment. A Linux system call allowlist applies to all worker threads before the first input byte. It excludes opening files, creating sockets and running other programs.

The processes share a container and network namespace. Keep the internal network, resource limits and gateway controls in place. Native non-Linux builds are for development and omit the Linux filter. See [the worker policy](restrict_linux.go) and [the font licenses](FONT-LICENSE.txt).

| HTTP status | What to do |
| --- | --- |
| 400 | Check the scene, projection and unsupported features. |
| 404 | Check the route and wait for registration after a gateway restart. |
| 413 | Reduce the source to 256 KiB or less. |
| 503 | Retry after a worker becomes available. |
| 504 | Simplify the scene or split it across diagrams. |

This is an independently maintained companion. Report issues here, not to the Kroki maintainers.
