# Host setup

How to set up the crawler and Grafana on the device that runs them, e.g. a Raspberry Pi.
The commands and their configuration are described in the [README](../README.md).

## Deployment

### Prerequisites on the target device

- `make` and `cron` installed (on Raspberry Pi OS: `sudo apt install make`).
- SSH access.
  The `make ssh` and `deploy*` targets need the environment variables `HOST_IP`, `HOST_USER` and `HOST_DIR`
  (the target folder relative to the home folder), e.g. set in a `.envrc` (direnv) or on the command line.
- The device's timezone is set as intended (`timedatectl`), as the cron times are in local time.

### Steps

1. Run `make deploy`.
   It builds the executable for the Raspberry Pi Zero and copies it (renamed without the `_linux_arm5` suffix,
   as the cron jobs expect), `grafana/` (with the dashboards) and the `Makefile` to `~/$(HOST_DIR)` on the device.
   Afterwards it creates or updates the database on the device with `./build/crawler migrate`.
   The installed files are only replaced after all of them have arrived, so if the connection is lost, just run it again.
   Without `make`, do the same manually: run `make build`, copy `build/crawler_linux_arm5` to
   `build/crawler` on the device, and copy `grafana/` and the `Makefile` next to it.
2. Copy the token files (`.grafana_token`, `.github_token`, `.dropbox_token`) next to the `build/` folder on the device.
   They are not part of the repository, see [Tokens](../README.md#tokens) for how to create them.
3. If the data of an existing installation should be kept, copy its `plugin.db` into the folder, replacing the
   empty one. The next step updates it to the latest version.
4. Run `make deploy-install` (or `make install-configure` in the folder on the device).
   This adds these cron jobs (`make configure-cron`) and creates or updates the database:
   - 03:00 to 03:15: the `load` commands, one after the other
   - 04:00: `backup`

   The commands run in that folder, so the database, logs and token files are all found at their defaults.
5. Verify: run `./build/crawler load grafana downloads` once by hand, then check `crontab -l` and the log files
   (or the crawler dashboard, see [Dashboards](#dashboards)).
   Running `make configure-cron` twice does not duplicate the entries.
   When moving to a new device, remove the cron jobs from the old one (`crontab -e`) so that only one device writes
   the backup and data.

### Updates

Run `make deploy` again. It also updates the database, the cron jobs, the dashboards and the Grafana configuration, unless the dashboards
were imported by hand (see [Dashboards](#dashboards)). Grafana only restarts if its configuration changed
or it is not running.

The cron jobs of the folder are replaced by the ones in the `Makefile`, so change their times there and not with `crontab -e`.

## Dashboards

`grafana/dashboards/` contains the Grafana dashboards for the collected data:

- `weekly_dashboard.json`: a short summary for the phone: last run of the crawler, latest plugin versions, and the downloads by
  plugin version and installs by Grafana version of the past 7 days.
- `overview_dashboard.json`: totals, downloads by release on grafana.com and GitHub, and installs by Grafana version.
- `over_time_dashboard.json`: downloads, growth of the active installs, and the shares of the plugin and Grafana versions
  over time. The bars are weeks, months, quarters or years, depending on the time range.
- `crawler_dashboard.json`: results, durations, errors and log lines of the crawler commands.

They are tested with Grafana 12.4. Days are in UTC, and the downloads found by a nightly crawl count for the day before.

They need a data source of the [SQLite plugin](https://grafana.com/grafana/plugins/frser-sqlite-datasource/) named **`PluginDB`**.
There are two ways to set them up:

- **Grafana runs on the same device as the crawler**: run `make configure-grafana` once in `~/$(HOST_DIR)` on the device,
  after the first `make deploy`. The `grafana` user needs [access to the folder](#access-to-the-database).
- **Grafana runs somewhere else**: add the data source by hand and point it to the database. Then import the JSON files
  (Dashboards > New > Import), also after every change.

`make configure-grafana` adds the data source, the dashboards, the [alert](#alert-for-failed-runs) and the
[settings](#settings) to Grafana. It needs `sudo` and restarts Grafana.

- It replaces an existing data source `PluginDB` and dashboards that were imported by hand, including changes made in
  Grafana. The UID of the data source changes to `PluginDB`, so own dashboards and alerts have to use the new one.
- Afterwards every `make deploy` updates all of it. Except for the dashboards, this needs `sudo` without a password, otherwise the
  deployment only prints a reminder.
- The dashboards cannot be saved in Grafana anymore. To change one, edit a copy in Grafana and put its exported JSON (not
  the variant for sharing externally) into `grafana/dashboards/`, with the `uid` and `title` of the original.

## Alert for failed runs

`grafana/provisioning/alerting/plugin-data-crawler.json` is a Grafana alert rule that also serves as a test for the alerting
of the SQLite plugin. Every hour it checks for commands whose last run failed or was aborted (still `running` after an hour).
The alert of a command resolves after its next successful run.

To test it, make a run fail on purpose. This does not load any data, and it can take up to an hour until Grafana notices it:

```sh
GITHUB_TOKEN=./missing ./build/crawler load github traffic
```

### Telegram

The alert sends a message with the latest error when a command failed, repeats it once a day while it keeps failing, and sends
another one after a successful run. This needs the token of a Telegram bot and the ID of the chat. Without them Grafana only shows the
alert.

Add them as secrets `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` for the
[deployment with GitHub Actions](#deploying-with-github-actions) and deploy. Without GitHub Actions, create a file
`.telegram_token` next to the `Makefile` before running `make deploy`:

```sh
TELEGRAM_BOT_TOKEN=<TOKEN>
TELEGRAM_CHAT_ID=<CHAT_ID>
```

The deployment copies the values to `.telegram_token` on the device and to the configuration of Grafana. Removing the secrets
does not remove them there. To stop the messages, delete `.telegram_token` on the device and deploy again.

## Deploying with GitHub Actions

The workflow `.github/workflows/deploy.yml` runs `make deploy` for the `main` branch. It only runs when it is started by
hand: Actions > Deploy > Run workflow. It does not run the tests, so check that they passed on `main`.

It updates an existing installation, so do the [first deployment](#deployment) by hand. This includes the cron
jobs and `make configure-grafana`, and `sudo` must not need a password. If any of this is missing, the workflow fails before it
changes the installation.

1. SSH on the device has to be reachable from the internet.
2. Create an SSH key without a passphrase that is only used for this. Add its public key to `~/.ssh/authorized_keys` on the
   device, with `restrict ` in front of it. This turns off everything that the deployment does not need, e.g. port forwarding.
3. Create the environment `raspberry-pi` on GitHub, limit its deployment branches to `main` and add these secrets to it:

   | Secret               | Value                                                   |
   | -------------------- | ------------------------------------------------------- |
   | `SSH_PRIVATE_KEY`    | The private key                                         |
   | `SSH_KNOWN_HOSTS`    | Output of `ssh-keyscan -t ed25519 -p <port> <HOST_IP>`  |
   | `SSH_PORT`           | Public SSH port. Only needed if it is not 22            |
   | `HOST_IP`            | Public address or host name of the device               |
   | `HOST_USER`          | User on the device                                      |
   | `HOST_DIR`           | Folder of the installation, relative to the home folder |
   | `TELEGRAM_BOT_TOKEN` | Optional, see [Telegram](#telegram)                     |
   | `TELEGRAM_CHAT_ID`   | Optional, see [Telegram](#telegram)                     |

## Running Grafana on a Raspberry Pi Zero 2

Use Grafana 12.4. Of the versions still receiving patches in December 2026, it needs the least memory, which is scarce on this
device. On a 32-bit system, use `armhf` instead of `arm64`:

```sh
wget https://dl.grafana.com/oss/release/grafana_12.4.18_arm64.deb
sudo apt install ./grafana_12.4.18_arm64.deb
sudo grafana-cli plugins install frser-sqlite-datasource
sudo systemctl enable grafana-server
```

### Settings

`make configure-grafana` applies the settings in `grafana/grafana-server.conf`, which mostly reduce the memory usage. They take
precedence over `/etc/grafana/grafana.ini`. Other settings, e.g. the domain, still belong there.

### Access to the database

The `grafana` user needs permission to pass through the home folder to the database. The second command keeps the token files
private. Run on the device:

```sh
chmod o+x ~
chmod 600 ~/<HOST_DIR>/.*_token
```

To check it, run `sudo -u grafana wc -c ~/<HOST_DIR>/plugin.db`. It prints the size of the database or `Permission denied`.
