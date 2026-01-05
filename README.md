# velo

*Latin "velo" — to veil, cover, hide*

## Why velo?

LUKS2 encryption protects your data, but it cannot hide *itself*—forensic tools can easily detect encrypted volumes by their headers. `velo` solves this by obfuscating the encryption signature, making your disk indistinguishable from random noise (statistically identical to a drive that has undergone a random secure wipe). Similar to VeraCrypt's hidden volume feature, it provides **plausible deniability**: there's no evidence that encryption exists at all.

## Features

- **Hardware Obfuscation**: Encrypts the LUKS header in-place
- **Virtual Remapping**: Access de-obfuscated data via `/dev/mapper/velo_{disk_name}` without modifying the physical disk
- **AES-256-CTR Encryption**: With zero-storage salt derived from disk metadata (Serial Number + WWN)
- **Forensic Safety**: Enforces strict policies to ensure "Total Deniability"

## Installation

### Prerequisites

Requires root privileges and the following tools:
- `blkid`
- `dmsetup`
- `cryptsetup`

### Building

```bash
git clone git@gitea.morix.site:hunser92/velo.git
cd velo

make build          # Standard build
make release        # Optimized build (smaller size, no debug symbols)
make release_upx    # Highly compressed build (requires UPX)
```

## Usage

All commands require root privileges.

### Commands

| Command | Description |
|---------|-------------|
| `ls` | List all disks |
| `lock` | Obfuscate a disk (encrypt headers) |
| `unlock` | De-obfuscate a disk (decrypt headers) |
| `toggle` | Toggle between locked/unlocked state based on current signature |
| `create` | Create a virtual device with de-obfuscated headers in RAM |
| `remove` | Remove a virtual device |

### Examples

```bash
# List all disks
sudo ./velo ls

# Lock a disk (prompts for password securely)
sudo ./velo lock --name sdb

# Unlock a disk
sudo ./velo unlock --name sdb --password "your-secret"

# Expose the locked disk as a virtual device at /dev/mapper/velo_sdb
sudo ./velo create --name sdb

# Remove the virtual device
sudo ./velo remove --name sdb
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

### Forensic Protection
 
- **Header Masking**: Removes the LUKS2 header and metadata area.
- **Secondary GPT Headers**: If found, the tool refuses to lock the disk to prevent forensic risk. Users must wipe the end of the disk manually if they want to reuse a previously partitioned drive.
- **Memory-only virtual devices**: Decrypted headers are stored in RAM (`/dev/shm`), everything is lost on reboot with no traces left on disk

> [!TIP]
> For maximum security, use a **live Linux distro**. This eliminates any risk of RAM contents being written to swap or hibernation files on disk.

### Strict Forensic Safety Policy

> [!IMPORTANT]
> `velo` enforces a "Raw-Only" policy for total deniability. The resulting disk appears identical to a securely wiped drive.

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

# 2. Create a raw LUKS2 container and format it (whole device, not a partition)
sudo cryptsetup luksFormat --type luks2 /dev/sdb
sudo cryptsetup luksOpen /dev/sdb sdb_crypt
sudo mkfs.ext4 /dev/mapper/sdb_crypt
sudo cryptsetup luksClose sdb_crypt

# 3. Verify
sudo blkid /dev/sdb
# Output: /dev/sdb: TYPE="crypto_LUKS" ...

# 4. Lock it
sudo ./velo lock --name sdb
# After locking, /dev/sdb no longer has a LUKS signature.
# It appears as random garbage/noise with no identifiable data.

# 5. Access it via virtual device (physical disk stays locked and unreadable)
sudo ./velo create --name sdb
# Virtual device appears at /dev/mapper/velo_sdb

# 6. Decrypt and mount the LUKS container from the virtual device
sudo cryptsetup luksOpen /dev/mapper/velo_sdb my_data
sudo mount /dev/mapper/my_data /mnt
# Or simply open /dev/mapper/velo_sdb in your file manager (it will prompt for LUKS password)
```

## License

MIT
