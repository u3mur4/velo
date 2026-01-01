# drmap (disk-remap)

A system tool for obfuscating and de-obfuscating disk headers using AES-256-CTR encryption. It renders disks unreadable by standard tools while allowing secure access through virtual device remapping.

## Features

- **Hardware Obfuscation**: Encrypts the first 4MiB and last 128KiB of the disk in-place
- **Virtual Remapping**: Access de-obfuscated data via `/dev/mapper/` without modifying the physical disk
- **AES-256-CTR Encryption**: With zero-storage salt derived from disk metadata (Serial Number + WWN)
- **Forensic Safety**: Enforces strict policies to ensure "Total Deniability"
- **File Manager Integration**: Dynamically generates udev rules for visibility in Nautilus and other file managers

## Installation

### Prerequisites

Requires root privileges and the following tools:
- `blkid`
- `dmsetup`
- `kpartx`
- `losetup`
- `udevadm`

### Building

```bash
git clone git@gitea.morix.site:hunser92/disk-remap.git
cd disk-remap

make build          # Standard build
make release        # Optimized build (requires UPX)
```

## Usage

All commands require root privileges.

### Commands

| Command | Description |
|---------|-------------|
| `ls` | List all disks and partitions in a tree format |
| `lock` | Obfuscate a disk (encrypt headers) |
| `unlock` | De-obfuscate a disk (decrypt headers) |
| `toggle` | Toggle between locked/unlocked state based on current signature |
| `create` | Create a virtual device with de-obfuscated headers in RAM |
| `remove` | Remove a virtual device |

### Examples

```bash
# List all disks
sudo ./drmap ls

# Lock a disk (prompts for password securely)
sudo ./drmap lock --name sdb

# Unlock a disk
sudo ./drmap unlock --name sdb --password "your-secret"

# Create a virtual device (appears at /dev/mapper/sdb_virtual)
sudo ./drmap create --name sdb

# Remove the virtual device
sudo ./drmap remove --name sdb
```

## CLI Reference

### Global Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--log-level` | `warning` | Set verbosity (`debug`, `info`, `warning`, `error`) |

### Disk Selection Flags

Available for `lock`, `unlock`, `toggle`, `create`, and `remove`:

| Flag | Shorthand | Description |
|------|-----------|-------------|
| `--name` | | Disk name (e.g., `sda`). Volatile—may change after reboot |
| `--serial` | | Disk serial number (persistent identifier) |
| `--wwn` | | World Wide Name (persistent identifier) |
| `--password` | `-p` | Encryption password. Prompts if not provided |
| `--skip-confirm` | | Skip the confirmation prompt |

> [!TIP]
> Use `--serial` or `--wwn` instead of `--name` for scripts and automation, as disk names can change after reboots or hardware changes.

## Security & Forensic Deniability

- **No password storage**: You must provide the exact same password used during locking to unlock or create virtual mappings
- **Signature verification**: Wrong passwords fail signature checks, preventing data corruption
- **Masked regions**:
  - **Header (4MiB)**: Hides LUKS2 header and metadata
  - **Tail (128KiB)**: Destroys "Ghost GPT" remnants from previous partition tables

### Strict Forensic Safety Policy

> [!IMPORTANT]
> `drmap` enforces a "Raw-Only" policy for total deniability. The resulting disk appears identical to a securely wiped drive.

**Allowed targets:**
- Raw LUKS2 disks (no partition table)
- Disks with no identifiable signatures (wiped/empty)

**Blocked targets:**
- Partitioned disks (GPT/MBR) — partition tables leak metadata
- Regular filesystems (ext4, NTFS, etc.) — backup superblocks exist mid-disk

### Creating a Compatible Device

```bash
# 1. Wipe the disk (recommended)
sudo dd if=/dev/urandom of=/dev/sdb bs=1M status=progress

# 2. Create a raw LUKS2 container (whole device, not a partition)
sudo cryptsetup luksFormat --type luks2 /dev/sdb

# 3. Verify
sudo blkid /dev/sdb
# Output: /dev/sdb: TYPE="crypto_LUKS" ...

# 4. Lock it
sudo ./drmap lock --name sdb
```

## License

MIT
