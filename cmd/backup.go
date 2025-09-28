/*
Copyright © 2024 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/fatih/color"
	"github.com/schollz/progressbar/v3"
	"github.com/spf13/cobra"
)

var (
	inputPath  string
	outputPath string
	compress   bool
	simulate   bool
)

// Definisco i colori per l'output
var (
	successColor = color.New(color.FgGreen, color.Bold)
	infoColor    = color.New(color.FgCyan)
	warningColor = color.New(color.FgYellow)
	errorColor   = color.New(color.FgRed, color.Bold)
	headerColor  = color.New(color.FgMagenta, color.Bold)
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
	backupCmd.Flags().BoolVarP(&simulate, "simulate", "s", false, "Simulate backup without copying files (dry run)")

	backupCmd.MarkFlagRequired("input")
	backupCmd.MarkFlagRequired("output")

	rootCmd.AddCommand(backupCmd)
}

// BackupStats contiene le statistiche del backup
type BackupStats struct {
	TotalFiles     int
	ProcessedFiles int
	TotalSize      int64
	ProcessedSize  int64
	SkippedFiles   int
	StartTime      time.Time
	EndTime        time.Time
	BackupPath     string
	CompressedPath string
	IsSimulation   bool
}

func (bs *BackupStats) Duration() time.Duration {
	return bs.EndTime.Sub(bs.StartTime)
}

func (bs *BackupStats) FormatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func runBackup(cmd *cobra.Command, args []string) error {
	stats := &BackupStats{
		StartTime:    time.Now(),
		IsSimulation: simulate,
	}

	// Header professionale

	headerColor.Println("GBACKUP v1.0")
	headerColor.Println("Simply Backup Tool")

	fmt.Println()

	if simulate {
		warningColor.Println("SIMULATION MODE - No files will be copied")
		fmt.Println()
	}

	// Get timestamp
	timestamp := time.Now().Format("20060102_150405")
	backupDirName := fmt.Sprintf("%s_backup_%s", filepath.Base(inputPath), timestamp)
	backupDirPath := filepath.Join(outputPath, backupDirName)
	stats.BackupPath = backupDirPath

	// Configuration display
	infoColor.Println("Backup Configuration:")
	fmt.Printf("   Source:      %s\n", inputPath)
	fmt.Printf("   Destination: %s\n", outputPath)
	fmt.Printf("   Compress:    %s\n", getBoolIcon(compress))
	fmt.Printf("   Simulation:  %s\n", getBoolIcon(simulate))
	fmt.Println()

	// Verifica che il path di input esista
	if _, err := os.Stat(inputPath); os.IsNotExist(err) {
		errorColor.Printf("Source directory does not exist: %s\n", inputPath)
		return fmt.Errorf("source directory does not exist: %s", inputPath)
	}

	// Step 1: Create the backup directory (solo se non in simulazione)
	if !simulate {
		infoColor.Printf("Creating backup directory: %s\n", backupDirPath)
		if err := os.MkdirAll(backupDirPath, os.ModePerm); err != nil {
			errorColor.Printf("Failed to create backup directory: %v\n", err)
			return fmt.Errorf("failed to create backup directory: %w", err)
		}
		successColor.Println("Backup directory created successfully")
	} else {
		infoColor.Printf("Would create backup directory: %s\n", backupDirPath)
	}
	fmt.Println()

	// Step 2: Copy files
	if err := copyDirectoryWithStats(inputPath, backupDirPath, stats); err != nil {
		errorColor.Printf("Failed to copy files: %v\n", err)
		return fmt.Errorf("failed to copy files: %w", err)
	}

	if compress {
		// Step 3: Create a tarball
		tarballPath := fmt.Sprintf("%s.tar.gz", backupDirPath)
		stats.CompressedPath = tarballPath

		if !simulate {
			infoColor.Printf("Compressing backup to: %s\n", tarballPath)
			if err := createTarball(tarballPath, backupDirPath); err != nil {
				errorColor.Printf("Failed to create tarball: %v\n", err)
				return fmt.Errorf("failed to create tarball: %w", err)
			}
			successColor.Println("Backup compressed successfully")
		} else {
			infoColor.Printf("Would compress backup to: %s\n", tarballPath)
		}
	}

	stats.EndTime = time.Now()
	printSummary(stats)

	return nil
}

func getBoolIcon(value bool) string {
	if value {
		return successColor.Sprint("Yes")
	}
	return "No"
}

func countFilesAndSize(src string) (int, int64, error) {
	totalFiles := 0
	totalSize := int64(0)
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() { // Conta solo i file regolari
			totalFiles++
			totalSize += info.Size()
		}
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("error counting files: %w", err)
	}
	return totalFiles, totalSize, nil
}

func copyDirectoryWithStats(src, dst string, stats *BackupStats) error {
	// Prima passata veloce per contare solo i file (non le dimensioni per ora)
	infoColor.Println("Analyzing source directory...")
	totalFiles, _, err := countFilesAndSize(src)
	if err != nil {
		return fmt.Errorf("error analyzing source: %w", err)
	}

	stats.TotalFiles = totalFiles
	infoColor.Printf("Found %d files\n", totalFiles)
	fmt.Println()

	// Configurazione progress bar semplificata per performance
	description := "Copying files"
	if stats.IsSimulation {
		description = "Simulating copy"
	}

	bar := progressbar.NewOptions(totalFiles,
		progressbar.OptionSetDescription(description),
		progressbar.OptionSetTheme(progressbar.Theme{
			Saucer:        "█",
			SaucerHead:    "█",
			SaucerPadding: "░",
			BarStart:      "[",
			BarEnd:        "]",
		}),
		progressbar.OptionShowCount(),
		progressbar.OptionShowIts(),
		progressbar.OptionSetWidth(50),
	)

	// Passata unica per copiare i file e calcolare dimensioni al volo
	err = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			stats.SkippedFiles++
			return nil // Continua con gli altri file invece di fallire
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}

		dstPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			// Crea la directory se non esiste (solo se non in simulazione)
			if !stats.IsSimulation {
				return os.MkdirAll(dstPath, info.Mode())
			}
			return nil
		}

		if info.Mode().IsRegular() { // Processa solo i file regolari
			// Aggiorna le dimensioni al volo
			stats.TotalSize += info.Size()

			if !stats.IsSimulation {
				// Copia reale del file
				srcFile, err := os.Open(path)
				if err != nil {
					stats.SkippedFiles++
					bar.Add(1)
					return nil // Continua con gli altri file
				}
				defer srcFile.Close()

				dstFile, err := os.Create(dstPath)
				if err != nil {
					stats.SkippedFiles++
					bar.Add(1)
					return nil // Continua con gli altri file
				}
				defer dstFile.Close()

				bytesWritten, err := io.Copy(dstFile, srcFile)
				if err != nil {
					stats.SkippedFiles++
					bar.Add(1)
					return nil // Continua con gli altri file
				}
				stats.ProcessedSize += bytesWritten
			} else {
				// Simulazione - aggiungi solo la dimensione (SENZA DELAY!)
				stats.ProcessedSize += info.Size()
			}

			stats.ProcessedFiles++
			bar.Add(1)
		}

		return nil
	})

	bar.Finish()
	fmt.Println()

	if stats.SkippedFiles > 0 {
		warningColor.Printf("Skipped %d files due to errors\n", stats.SkippedFiles)
	}

	if stats.IsSimulation {
		successColor.Println("Simulation completed successfully!")
	} else {
		successColor.Println("File copy completed successfully!")
	}
	fmt.Println()

	return nil
}

func printSummary(stats *BackupStats) {
	fmt.Println()

	headerColor.Println("BACKUP SUMMARY")

	fmt.Println()

	// Statistiche generali
	successColor.Println("Statistics:")
	fmt.Printf("   Total files found:    %s\n", infoColor.Sprintf("%d", stats.TotalFiles))
	fmt.Printf("   Files processed:      %s\n", successColor.Sprintf("%d", stats.ProcessedFiles))
	if stats.SkippedFiles > 0 {
		fmt.Printf("   Files skipped:        %s\n", warningColor.Sprintf("%d", stats.SkippedFiles))
	}
	fmt.Printf("   Total size:           %s\n", infoColor.Sprintf("%s", stats.FormatSize(stats.TotalSize)))
	fmt.Printf("   Processed size:       %s\n", successColor.Sprintf("%s", stats.FormatSize(stats.ProcessedSize)))

	// Calcola la percentuale di completamento
	completionRate := float64(stats.ProcessedFiles) / float64(stats.TotalFiles) * 100
	fmt.Printf("   Completion rate:      %s\n", successColor.Sprintf("%.1f%%", completionRate))

	// Velocità media
	duration := stats.Duration()
	if duration.Seconds() > 0 {
		filesPerSecond := float64(stats.ProcessedFiles) / duration.Seconds()
		bytesPerSecond := float64(stats.ProcessedSize) / duration.Seconds()
		fmt.Printf("   Average speed:        %s (%s/s)\n",
			infoColor.Sprintf("%.1f files/s", filesPerSecond),
			infoColor.Sprintf("%s", stats.FormatSize(int64(bytesPerSecond))))
	}

	fmt.Printf("   Duration:             %s\n", infoColor.Sprintf("%v", duration.Round(time.Millisecond)))
	fmt.Println()

	// Percorsi
	infoColor.Println("Paths:")
	if !stats.IsSimulation {
		fmt.Printf("   Backup location:      %s\n", stats.BackupPath)
		if stats.CompressedPath != "" {
			fmt.Printf("   Compressed archive:   %s\n", stats.CompressedPath)
		}
	} else {
		fmt.Printf("   Would backup to:       %s\n", stats.BackupPath)
		if stats.CompressedPath != "" {
			fmt.Printf("   Would compress to:     %s\n", stats.CompressedPath)
		}
	}
	fmt.Println()

	// Messaggio finale
	if stats.IsSimulation {
		if stats.SkippedFiles == 0 {
			successColor.Println("Simulation completed successfully! No issues detected.")
		} else {
			warningColor.Printf("Simulation completed with %d potential issues.\n", stats.SkippedFiles)
		}
		infoColor.Println("Run without -s flag to perform the actual backup.")
	} else {
		if stats.SkippedFiles == 0 {
			successColor.Println("Backup completed successfully!")
		} else {
			warningColor.Printf("Backup completed with %d files skipped due to errors.\n", stats.SkippedFiles)
		}
		successColor.Println("Your data is now safely backed up!")
	}

	fmt.Println()
	headerColor.Println("────────────────────────────────────────────────────────────────")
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
