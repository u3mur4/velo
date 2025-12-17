package main

import (
	"fmt"
	"os"

	"github.com/jaypipes/ghw"
	"github.com/spf13/cobra"
	diskremap "github.com/u3mur4/disk-remap"
)

func makeSureDisk(disk *ghw.Disk) {
	fmt.Printf("Disk: %v\n", disk)
	answer := ""
	fmt.Print("Are you sure you want to format this disk? (YES/NO) ")
	fmt.Scanln(&answer)
	if answer != "YES" {
		os.Exit(-1)
	}
}

func main() {
	var rootCmd = &cobra.Command{Use: "disk-remap"}

	var lockCmd = &cobra.Command{
		Use:   "lock [DEVICE]",
		Short: "Lock the specified disk",
		Run: func(cmd *cobra.Command, args []string) {
			// disk, err := getDisk(args)
			// // if we cannot get the default this just exit
			// if err != nil && len(args) == 0 {
			// 	return
			// }
			// exitIfErr(err)
			// // makeSureDisk(disk)

			// file, err := get1MBlock(disk)
			// exitIfErr(err)
			// defer os.Remove(file)

			// status, err := CheckDevice(file)
			// exitIfErr(err)
			// if !status.HasSignature {
			// 	return
			// }

			// err = toogle(file)
			// exitIfErr(err)

			// err = set1MBlock(disk, file)
			// exitIfErr(err)

		},
	}
	
	var unlockCmd = &cobra.Command{
		Use:   "unlock [DEVICE]",
		Short: "Unlock the specified disk",
		Run: func(cmd *cobra.Command, args []string) {
		},
	}

	var toogleCmd = &cobra.Command{
		Use:   "toggle [DEVICE]",
		Short: "Toggle lock/unlock state of the specified disk",
		Run: func(cmd *cobra.Command, args []string) {
			// disk, err := getDisk(args)
			// exitIfErr(err)
			// makeSureDisk(disk)

			// file, err := get1MBlock(disk)
			// exitIfErr(err)
			// defer os.Remove(file)

			// err = toogle(file)
			// exitIfErr(err)

			// err = set1MBlock(disk, file)
			// exitIfErr(err)
		},
	}

	var listCmd = &cobra.Command{
		Use:   "list",
		Short: "List all disks",
		Long:  `List all disks in the system.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			disks, err := diskremap.All()
			if err != nil {
				return  err
			}

			for _, disk := range disks {
				fmt.Printf("Disk: %s, Model: %s, WWN: %s, Serial Number: %s, Size: %d bytes\n", disk.Name, disk.Model, disk.WWN, disk.SerialNumber, disk.SizeBytes)
			}

			return nil
		},
	}

	rootCmd.AddCommand(lockCmd)
	rootCmd.AddCommand(unlockCmd)
	rootCmd.AddCommand(toogleCmd)

	rootCmd.AddCommand(listCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
