/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
)

var (
	inputPath  string
	outputPath string
	compress   bool
)

// backupCmd represents the backup command
var backupCmd = &cobra.Command{
	Use:   "backup",
	Short: "Creates a backup of the specified directory",
	Long:  "Creates a backup of the specified directory",
	RunE:  runBackup,
}

func init() {
	backupCmd.Flags().StringVarP(&inputPath, "input", "i", "", "Path of the directory to backup (required)")
	backupCmd.Flags().StringVarP(&outputPath, "output", "o", "", "Destination path for the backup (required)")
	backupCmd.Flags().BoolVarP(&compress, "compress", "c", false, "Compress the backup directory")

	backupCmd.MarkFlagRequired("input")
	backupCmd.MarkFlagRequired("output")

	rootCmd.AddCommand(backupCmd)
}

func runBackup(cmd *cobra.Command, args []string) error {
	// Get timestamp
	timestamp := time.Now().Format("20060102_150405")
	backupDirName := fmt.Sprintf("%s_backup_%s", filepath.Base(inputPath), timestamp)
	backupDirPath := filepath.Join(outputPath, backupDirName)

	fmt.Printf("Input Path: %s\n", inputPath)
	fmt.Printf("Output Path: %s\n", outputPath)
	fmt.Printf("Compress: %t\n", compress)

	// Step 1: Create the backup directory
	fmt.Printf("Creating backup directory at: %s\n", backupDirPath)
	if err := os.MkdirAll(backupDirPath, os.ModePerm); err != nil {
		return fmt.Errorf("failed to create backup directory: %w", err)
	}

	// Step 2: Copy files from inputPath to backupDirPath
	fmt.Printf("Copying files from %s to %s\n", inputPath, backupDirPath)
	if err := copyDirectory(inputPath, backupDirPath); err != nil {
		return fmt.Errorf("failed to copy files: %w", err)
	}

	if compress {
		// Step 3: Create a tarball
		tarballPath := fmt.Sprintf("%s.tar.gz", backupDirPath)
		fmt.Printf("Compressing backup to: %s\n", tarballPath)
		if err := createTarball(tarballPath, backupDirPath); err != nil {
			return fmt.Errorf("failed to create tarball: %w", err)
		}
	} else {
		fmt.Println("Skipping compression")
	}

	fmt.Println("Backup completed successfully!")
	return nil
}

func countFiles(src string) (int, error) {
	totalFiles := 0
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() { // Conta solo i file regolari
			totalFiles++
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("error counting files: %w", err)
	}
	return totalFiles, nil
}

func copyDirectory(src, dst string) error {
	// Prima passata per contare i file
	totalFiles, err := countFiles(src)
	if err != nil {
		log.Fatalf("Error counting files: %v\n", err)
	}

	// Seconda passata per copiare i file e aggiornare i progressi
	fmt.Printf("Starting file copy: %d files to process\n", totalFiles)

	processedFiles := 0
	err = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}

		dstPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			// Crea la directory se non esiste
			return os.MkdirAll(dstPath, info.Mode())
		}

		if info.Mode().IsRegular() { // Copia solo i file regolari
			srcFile, err := os.Open(path)
			if err != nil {
				return err
			}
			defer srcFile.Close()

			dstFile, err := os.Create(dstPath)
			if err != nil {
				return err
			}
			defer dstFile.Close()

			if _, err := io.Copy(dstFile, srcFile); err != nil {
				return err
			}

			// Aggiorna il contatore e mostra i progressi
			processedFiles++
			fmt.Printf("Processed %d/%d files\r", processedFiles, totalFiles)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("error during file copy: %w", err)
	}

	fmt.Println("\nFile copy completed!")
	return nil
}

func createTarball(outputPath, sourceDir string) error {
	file, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer file.Close()

	gzWriter := gzip.NewWriter(file)
	defer gzWriter.Close()

	tarWriter := tar.NewWriter(gzWriter)
	defer tarWriter.Close()

	return filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}

		header, err := tar.FileInfoHeader(info, path)
		if err != nil {
			return err
		}

		header.Name = relPath
		if err := tarWriter.WriteHeader(header); err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		_, err = io.Copy(tarWriter, file)
		return err
	})
}
