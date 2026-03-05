# velo

*Latin "velo" — to veil, cover, hide*

> [!WARNING]
> This application is still in **beta stage**. Make sure you have a backup of your data before using velo. Use at your own risk.

## Why velo?

LUKS2 encryption protects your data, but it cannot hide *itself*—forensic tools can easily detect encrypted volumes by their headers. `velo` solves this by encrypting the LUKS header in-place, making your disk indistinguishable from random noise (statistically identical to a drive that has undergone a random secure wipe). Similar to VeraCrypt's hidden volume feature, it provides **plausible deniability**: there's no evidence that encryption exists at all.

## Features

- **Hardware Encryption**: Encrypts the LUKS header in-place using AES-256-CTR with zero-storage salt derived from disk metadata (Serial Number + WWN)
- **Virtual Remapping**: Access data via `/dev/mapper/velo_{disk_name}` without modifying the physical disk

## Installation

### Building

```bash
git clone github.com/u3mur4/velo.git
cd velo

make build          # Standard build
make release        # Optimized build (smaller size, no debug symbols)
make release_upx    # Highly compressed build (requires UPX)
```

## Usage

### Commands

| Command | Description |
|---------|-------------|
| `ls` | List all disks |
| `lock` | Encrypt the LUKS header in-place |
| `unlock` | Decrypt the LUKS header |
| `toggle` | Toggle between encrypted/decrypted state based on current signature |
| `create` | Create a virtual device with decrypted headers in RAM |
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
- **Memory-only virtual devices**: Decrypted headers are stored in RAM (`/dev/shm`), everything is lost on reboot with no traces left on disk

> [!TIP]
> For maximum security, use a **live Linux distro**. This eliminates any risk of RAM contents being written to swap or hibernation files on disk.

### Strict Forensic Safety Policy

> [!IMPORTANT]
> `velo` enforces a "Raw-Only" policy for total deniability. The resulting disk appears identical to a securely wiped drive.

**Allowed targets:**
- Raw LUKS2 disks (no partition table)

### Creating a Compatible Device

```bash
# 1. Wipe the disk (recommended) to remove any old signatures and residual data
sudo dd if=/dev/urandom of=/dev/sdb bs=1M status=progress

# 2. Create a raw LUKS2 container and format it (whole device, not a partition)
sudo cryptsetup luksFormat --type luks2 /dev/sdb
sudo cryptsetup luksOpen /dev/sdb sdb_crypt
sudo mkfs.ext4 /dev/mapper/sdb_crypt
sudo cryptsetup luksClose sdb_crypt

# 3. Verify
sudo cryptsetup luksDump /dev/sdb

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
