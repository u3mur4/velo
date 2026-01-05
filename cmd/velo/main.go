package main

import (
	"fmt"
	"os"
	"slices"
	"syscall"

	"gitea.morix.site/velo"
	"github.com/jaypipes/ghw"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var (
	Version = "dev"
	Commit  = "none"
)

func getPassword(cmd *cobra.Command) (string, error) {
	password, _ := cmd.Flags().GetString("password")
	if password != "" {
		return password, nil
	}

	fmt.Print("Enter password: ")
	bytePassword, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println() // Add newline after password entry
	if err != nil {
		return "", fmt.Errorf("failed to read password: %w", err)
	}

	fmt.Print("Confirm password: ")
	byteConfirm, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println() // Add newline after password entry
	if err != nil {
		return "", fmt.Errorf("failed to read password confirmation: %w", err)
	}

	if string(bytePassword) != string(byteConfirm) {
		return "", fmt.Errorf("passwords do not match")
	}

	return string(bytePassword), nil
}

func makeSureDisk(disk *ghw.Disk) {
	fmt.Printf("%v\n", disk)
	answer := ""
	fmt.Print("Are you sure you selected the right disk? (YES/NO) ")
	fmt.Scanln(&answer)
	if answer != "YES" {
		// Exit immediately to prevent any further actions by the caller
		os.Exit(-1)
	}
}

func buildDiskFilterOptions(cmd *cobra.Command) (velo.FilterOptions, error) {
	opts := velo.FilterOptions{}

	name, err := cmd.Flags().GetString("name")
	if err != nil {
		return opts, err
	}
	opts.Name = name

	wwn, err := cmd.Flags().GetString("wwn")
	if err != nil {
		return opts, err
	}
	opts.WWN = wwn

	serialNumber, err := cmd.Flags().GetString("serial")
	if err != nil {
		return opts, err
	}
	opts.SerialNumber = serialNumber

	return opts, nil
}

func exitIfError(err error) {
	if err != nil {
		os.Exit(1)
	}
}

func getDiskFromCommand(cmd *cobra.Command) (*ghw.Disk, error) {
	opts, err := buildDiskFilterOptions(cmd)
	if err != nil {
		return nil, err
	}

	disk, err := velo.Find(opts)
	if err != nil {
		return nil, err
	}

	return disk, nil
}

// formatBytes converts bytes to human-readable format
func formatBytes(bytes uint64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(bytes)
	unitIndex := 0

	for value >= 1024 && unitIndex < len(units)-1 {
		value /= 1024
		unitIndex++
	}

	if unitIndex == 0 {
		return fmt.Sprintf("%d B", int64(value))
	}
	return fmt.Sprintf("%.1f %s", value, units[unitIndex])
}

// truncate shortens a string to maxLen, adding "..." if truncated.
// If skip is true, it returns the string as is.
func truncate(s string, maxLen int, skip bool) string {
	if skip || len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// orDash returns "-" if s is empty
func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// printDisksTable prints all disks in a compact table format
func printDisksTable(disks []*ghw.Disk, verbose bool) {
	// Column widths
	const (
		colName     = 12
		colModel    = 24
		colSize     = 10
		colSerial   = 18
		colWWN      = 18
		colType     = 8
		colLockable = 8
	)

	// Header
	fmt.Printf("%-*s %-*s %*s  %-*s %-*s %-*s %-*s\n",
		colName, "NAME",
		colModel, "MODEL",
		colSize, "SIZE",
		colSerial, "SERIAL",
		colWWN, "WWN",
		colType, "TYPE",
		colLockable, "LOCKABLE")

	for _, disk := range disks {
		// Check if disk is lockable
		lockable := "✓"
		if err := velo.CheckForensicSafety(disk); err != nil {
			lockable = "✗"
		}
		if status, err := velo.Status(disk); err == nil && !(status.HasSignature && status.Type == "crypto_LUKS") {
			lockable = "✗"
		}

		// Get disk type (HDD, SSD, etc.)
		diskType := disk.DriveType.String()

		// Print disk row
		fmt.Printf("%-*s %-*s %*s  %-*s %-*s %-*s %-*s\n",
			colName, truncate(disk.Name, colName, verbose),
			colModel, truncate(orDash(disk.Model), colModel, verbose),
			colSize, formatBytes(disk.SizeBytes),
			colSerial, truncate(orDash(disk.SerialNumber), colSerial, verbose),
			colWWN, truncate(orDash(disk.WWN), colWWN, verbose),
			colType, truncate(diskType, colType, verbose),
			colLockable, lockable)
	}
}

func main() {
	var logLevel string
	var rootCmd = &cobra.Command{
		Use:   "velo",
		Short: "Obfuscate LUKS2 headers for plausible deniability",
		Long:  "velo (Latin: to veil, cover, hide) is a tool designed to protect your data by obfuscating LUKS2 encryption headers. By encrypting the first 4MiB of a disk, velo makes it indistinguishable from random noise, providing plausible deniability against forensic tools.",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			velo.InitLog(logLevel)

			notRequiresRootCmds := []string{"ls"}
			if !velo.IsRoot() && !slices.Contains(notRequiresRootCmds, cmd.Name()) {
				return fmt.Errorf("this command must be run as root")
			}
			return velo.CheckDependencies()
		},
		Version: fmt.Sprintf("%s (commit: %s)", Version, Commit),
	}

	rootCmd.SetVersionTemplate(`{{with .Name}}{{ . }}{{end}} version {{.Version}}
`)

	rootCmd.PersistentFlags().StringVar(&logLevel, "log-level", "warning", "Log level (debug, info, warning, error)")

	var lockCmd = &cobra.Command{
		Use:          "lock",
		Short:        "Obfuscate a disk by encrypting its headers",
		Long:         "Encrypt the first 4MiB of the specified disk in-place using AES-256-CTR. This removes the LUKS2 signature, making the disk appear as random noise (statistically identical to a wiped drive).",
		SilenceUsage: true,
		Run: func(cmd *cobra.Command, args []string) {
			disk, err := getDiskFromCommand(cmd)
			exitIfError(err)

			password, err := getPassword(cmd)
			exitIfError(err)

			skipConfirm, _ := cmd.Flags().GetBool("skip-confirm")
			if !skipConfirm {
				makeSureDisk(disk)
			}

			err = velo.Lock(disk, password)
			exitIfError(err)
		},
	}

	var unlockCmd = &cobra.Command{
		Use:   "unlock",
		Short: "De-obfuscate a disk by decrypting its headers",
		Long:  "Decrypt the first 4MiB of the specified disk in-place, restoring the original LUKS2 headers. This makes the encrypted volume detectable by standard system tools again.",
		Run: func(cmd *cobra.Command, args []string) {
			disk, err := getDiskFromCommand(cmd)
			exitIfError(err)

			password, err := getPassword(cmd)
			exitIfError(err)

			skipConfirm, _ := cmd.Flags().GetBool("skip-confirm")
			if !skipConfirm {
				makeSureDisk(disk)
			}

			err = velo.Unlock(disk, password)
			exitIfError(err)
		},
	}

	var toggleCmd = &cobra.Command{
		Use:   "toggle",
		Short: "Toggle between locked and unlocked state",
		Long:  "Detect the current state of the disk (obfuscated or de-obfuscated) based on its signature and switch to the opposite state.",
		Run: func(cmd *cobra.Command, args []string) {
			disk, err := getDiskFromCommand(cmd)
			exitIfError(err)

			password, err := getPassword(cmd)
			exitIfError(err)

			skipConfirm, _ := cmd.Flags().GetBool("skip-confirm")
			if !skipConfirm {
				makeSureDisk(disk)
			}

			err = velo.Toggle(disk, password)
			exitIfError(err)
		},
	}

	var lsCmd = &cobra.Command{
		Use:   "ls",
		Short: "List system disks",
		Long:  "List all disks in the system in a compact table format. It indicates which disks are 'lockable' according to velo's strict forensic safety policies (e.g., raw LUKS2 disks without partition tables).",
		RunE: func(cmd *cobra.Command, args []string) error {
			disks, err := velo.All()
			if err != nil {
				return err
			}

			if len(disks) == 0 {
				fmt.Println("No disks found.")
				return nil
			}

			verbose, _ := cmd.Flags().GetBool("verbose")
			printDisksTable(disks, verbose)
			return nil
		},
	}
	lsCmd.Flags().BoolP("verbose", "v", false, "Print full data without truncation")

	var createCmd = &cobra.Command{
		Use:   "create",
		Short: "Create a virtual device with de-obfuscated headers",
		Long:  "Create a virtual device mapper (appearing at /dev/mapper/velo_{name}) that exposes the de-obfuscated headers without modifying the physical disk. Decrypted headers are stored in RAM (/dev/shm) for forensic safety.",
		Run: func(cmd *cobra.Command, args []string) {
			disk, err := getDiskFromCommand(cmd)
			exitIfError(err)

			password, err := getPassword(cmd)
			exitIfError(err)

			skipConfirm, _ := cmd.Flags().GetBool("skip-confirm")
			if !skipConfirm {
				makeSureDisk(disk)
			}

			err = velo.Create(disk, password)
			exitIfError(err)
		},
	}

	var removeCmd = &cobra.Command{
		Use:   "remove",
		Short: "Remove a virtual device mapper",
		Long:  "Remove the virtual device created by the 'create' command and clean up associated temporary files.",
		Run: func(cmd *cobra.Command, args []string) {
			disk, err := getDiskFromCommand(cmd)
			exitIfError(err)

			skipConfirm, _ := cmd.Flags().GetBool("skip-confirm")
			if !skipConfirm {
				makeSureDisk(disk)
			}

			err = velo.Remove(disk)
			exitIfError(err)
		},
	}

	rootCmd.AddCommand(lockCmd)
	rootCmd.AddCommand(unlockCmd)
	rootCmd.AddCommand(toggleCmd)

	rootCmd.AddCommand(lsCmd)

	rootCmd.AddCommand(createCmd)
	rootCmd.AddCommand(removeCmd)

	// Add flags for disk selection to lock, unlock, and toggle commands
	for _, cmd := range []*cobra.Command{lockCmd, unlockCmd, toggleCmd, createCmd, removeCmd} {
		cmd.Flags().String("name", "", "Disk name (e.g., sda, sdb)")
		cmd.Flags().String("wwn", "", "Disk WWN (World Wide Name)")
		cmd.Flags().String("serial", "", "Disk serial number")
		cmd.Flags().Bool("skip-confirm", false, "Skip confirmation prompt")
		cmd.Flags().StringP("password", "p", "", "Password for obfuscation")
	}

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
