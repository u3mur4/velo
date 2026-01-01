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

### Forensic Protection
By default, `drmap` masks the **last 128KiB** of the disk. This is critical for GPT-partitioned disks, which store a backup of the partition table at the end of the drive. Without tail-masking, a forensic investigator could easily prove the existence of hidden partitions. When both the header (4MiB) and tail (128KiB) are masked using AES, the disk state is indistinguishable from a drive that has undergone a generic "secure wipe".

## License
MIT
