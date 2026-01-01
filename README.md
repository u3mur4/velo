# drmap (disk-remap)

`drmap` is a powerful system tool designed to obfuscate and de-obfuscate disk headers. It allows you to "lock" disks by scrambling their partition tables and filesystem signatures (covering up to 4MiB), rendering them unreadable by standard tools, and "unlock" them securely when needed.

It also supports creating **virtual remapped devices**, allowing you to access your data through a decrypted in-memory header while the physical disk remains obfuscated on the hardware.

## Features

- **Hardware Obfuscation**: Scrambles the first 4MiB of the disk in-place.
- **Stealth Protection**: Automatically obfuscates the end of the disk (last 128KiB) to destroy Secondary GPT backups, ensuring "total deniability".
- **Virtual Remapping**: Access de-obfuscated data via `/dev/mapper/` without modifying the physical hardware state.
- **Enhanced Security**: 
    - Forced **AES-256-CTR** encryption.
    - Secure password handling with hidden stdin entry.
    - **Zero-storage salt**: Uses disk metadata (Serial Number, WWN) as a unique salt for every disk.
- **Smart Partitioning**: Automatically handles partition mappings for virtual devices using `kpartx`.
- **File Manager Integration**: Dynamically generates `udev` rules to make virtual disks visible in Nautilus and other file managers.
- **Safety First**: Performs signature verification (`blkid`) before writing de-obfuscated data back to hardware.

## Installation

### Prerequisites

The following tools must be installed on your Linux system:
- `root` privileges
- `blkid`
- `dmsetup`
- `losetup`
- `kpartx`
- `udevadm`

### Building

```bash
# Clone the repository
git clone git@gitea.morix.site:hunser92/disk-remap.git
cd disk-remap

# Standard build
make build

# Optimized release build (requires UPX for compression)
make release
```

The resulting binary will be named `drmap`.

## Usage

**Note: All commands must be run as root.**

### Listing Disks
List all disks and partitions in a tree format:
```bash
sudo ./drmap ls
```

### Locking and Unlocking
Obfuscate a disk using AES encryption:
```bash
# Lock a disk (will prompt for password securely)
sudo ./drmap lock --name sdb

# Unlock a disk (providing password via flag - less secure)
sudo ./drmap unlock --name sdb --password "your-secret"
```

### Virtual Access
Access a locked disk without modifying the hardware header:
```bash
# Create a virtual device
sudo ./drmap create --name sdb

# The device will appear at /dev/mapper/sdb_virtual and its partitions at /dev/mapper/sdb_virtualp1, etc.
# It will also show up in your File Manager.

# Cleanup
sudo ./drmap remove --name sdb
```

## CLI Reference

### Global Flags
- `--log-level`: Set verbosity (`debug`, `info`, `warning`, `error`).

### Command Specific Flags
These flags are available for `lock`, `unlock`, `toggle`, `create`, and `remove`:

> [!NOTE]
> While you can identify disks by `--name` (e.g., `sdb`), this identifier is volatile and can change after a reboot or hardware change. For persistent and precise selection, we recommend using `--wwn` or `--serial`.

| Flag | Shorthand | Description |
|------|-----------|-------------|
| `--name` | | Filter by disk name (e.g., sda) |
| `--serial` | | Filter by disk serial number (persistent) |
| `--wwn` | | Filter by World Wide Name (persistent) |
| `--password`| `-p` | Security password (prompts if missing) |
| `--skip-confirm`| | Skip the confirmation prompt |

## Security & Forensic Deniability

`drmap` does **not** store your passwords or keys. If you lock a disk with a password, you **must** provide the exact same password to unlock or create a virtual mapping. Data recovered with the wrong password will fail signature verification and will not be written back to disk, protecting you from corruption.

### Total Deniability Requirements

> [!IMPORTANT]
> To achieve "Total Deniability" (making the disk indistinguishable from a secure wipe), `drmap` enforces a strict **"Raw-Only"** policy.

- **Supported Targets**:
    - **Raw LUKS2 Disks**: Disks formatted with LUKS2 directly (no partition table).
    - **Fresh/Wiped Disks**: Disks containing no identifiable signatures.
- **Blocked Targets**:
    - **Partitioned Disks (GPT/MBR)**: Even if they contain LUKS partitions, the primary/secondary tables and partition offsets leak metadata.
    - **Regular Filesystems (Ext4, NTFS, etc.)**: These leak backup metadata (superblocks) in the middle of the disk that `drmap` cannot hide.

If you try to lock an unsafe target, `drmap` will block the operation and warn you about the metadata risk.

### How to Create a Compatible Device

To create a forensically safe disk that `drmap` can lock, follow these steps:

1. **Wipe the target disk** (Optional but recommended):
   ```bash
   sudo dd if=/dev/urandom of=/dev/sdb bs=1M status=progress
   ```

2. **Create a Raw LUKS2 container**:
   ```bash
   # Format the WHOLE device, not a partition (sdb, not sdb1)
   sudo cryptsetup luksFormat --type luks2 /dev/sdb
   ```

3. **Verify the signature**:
   ```bash
   sudo blkid /dev/sdb
   # Should show: /dev/sdb: TYPE="crypto_LUKS" ...
   ```

You can now use `sudo ./drmap lock --name sdb` to obfuscate it.

### Forensic Protection

By default, `drmap` masks the first **4MiB** and the **last 128KiB** of the disk using AES-256-CTR.

- **Header Masking (4MiB)**: Removes the primary LUKS2 header and metadata area.
- **Tail Masking (128KiB)**: To ensure "Total Deniability", we mask the end of the disk even on Raw-Only devices. This prevents **"Ghost GPT"** leaks—remnants of a partition table that might have existed on the disk *before* it was formatted as LUKS2. 

The resulting disk state is statistically identical to a drive that has undergone a random secure wipe.

## License
MIT
