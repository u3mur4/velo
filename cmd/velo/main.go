package main

import (
	"fmt"
	"os"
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
		fmt.Fprintln(os.Stderr, err)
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
		return fmt.Sprintf("%d %s", int64(value), units[unitIndex])
	}
	return fmt.Sprintf("%.2f %s", value, units[unitIndex])
}

// printDiskWithPartitions prints disk info and partitions in a tree format
func printDiskWithPartitions(disk *ghw.Disk) {
	// Print disk header
	fmt.Printf("├─ Disk: %s\n", disk.Name)
	fmt.Printf("│  ├─ Model: %s\n", disk.Model)
	fmt.Printf("│  ├─ WWN: %s\n", disk.WWN)
	fmt.Printf("│  ├─ Serial Number: %s\n", disk.SerialNumber)
	fmt.Printf("│  ├─ Size: %s (%d bytes)\n", formatBytes(disk.SizeBytes), disk.SizeBytes)
	fmt.Printf("│  ├─ Vendor: %s\n", disk.Vendor)
	fmt.Printf("│  ├─ Drive Type: %s\n", disk.DriveType)
	fmt.Printf("│  ├─ Removable: %v\n", disk.IsRemovable)
	fmt.Printf("│  ├─ Physical Block Size: %d bytes\n", disk.PhysicalBlockSizeBytes)
	fmt.Printf("│  ├─ Bus Path: %s\n", disk.BusPath)

	// Print partitions
	if len(disk.Partitions) == 0 {
		fmt.Printf("│  └─ Partitions: None\n")
	} else {
		fmt.Printf("│  └─ Partitions:\n")
		for i, partition := range disk.Partitions {
			isLast := i == len(disk.Partitions)-1
			prefix := "│     ├─"
			if isLast {
				prefix = "│     └─"
			}

			fmt.Printf("%s Name: %s\n", prefix, partition.Name)

			// Format partition details
			subPrefix := "│     │  "
			if isLast {
				subPrefix = "│        "
			}

			fmt.Printf("%s├─ Label: %s\n", subPrefix, partition.Label)
			fmt.Printf("%s├─ Mount Point: %s\n", subPrefix, partition.MountPoint)
			fmt.Printf("%s├─ Size: %s (%d bytes)\n", subPrefix, formatBytes(partition.SizeBytes), partition.SizeBytes)
			fmt.Printf("%s├─ Type: %s\n", subPrefix, partition.Type)
			fmt.Printf("%s├─ UUID: %s\n", subPrefix, partition.UUID)
			fmt.Printf("%s├─ Filesystem Label: %s\n", subPrefix, partition.FilesystemLabel)
			fmt.Printf("%s└─ Read Only: %v\n", subPrefix, partition.IsReadOnly)
		}
	}
	fmt.Println()
}

func main() {
	var logLevel string
	var rootCmd = &cobra.Command{
		Use: "velo",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			velo.InitLog(logLevel)

			if !velo.IsRoot() {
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
		Short:        "Lock the specified disk",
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
		Short: "Unlock the specified disk",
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
		Short: "Toggle lock/unlock state of the specified disk",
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
		Short: "List all disks",
		Long:  `List all disks in the system with their partitions and detailed information.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			disks, err := velo.All()
			if err != nil {
				return err
			}

			if len(disks) == 0 {
				fmt.Println("No disks found.")
				return nil
			}

			fmt.Println("System Disks:")
			fmt.Println()

			for i, disk := range disks {
				if i == len(disks)-1 {
					// Last disk
					fmt.Printf("└─ ")
					printDiskWithPartitions(disk)
				} else {
					fmt.Printf("├─ ")
					printDiskWithPartitions(disk)
				}
			}

			return nil
		},
	}

	var createCmd = &cobra.Command{
		Use:   "create",
		Short: "Create a new disk remap",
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
		Short: "Remove an existing disk remap",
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
