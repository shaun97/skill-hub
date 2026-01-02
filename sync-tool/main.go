package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

func main() {
	skillsDir := "../skills"
	skills, err := findSkillFiles(skillsDir)
	if err != nil {
		fmt.Println("Error finding skill files:", err)
	}

	syncLocations := []string{
		filepath.Join(os.Getenv("HOME"), ".config", "opencode/skill"),
		filepath.Join(os.Getenv("HOME"), ".codex/skills"),
	}

	if err := syncSkills(skills, syncLocations); err != nil {
		fmt.Println("❌ Sync failed:", err)
		return
	}

	fmt.Println("✅ All skills synced successfully!")
}

func syncSkills(paths []string, locations []string) error {
	// Get source skill directory names
	sourceSkillNames := make(map[string]bool)
	sourceSkillDirs := make(map[string]string)
	for _, path := range paths {
		skillDir := filepath.Dir(path)
		skillName := filepath.Base(skillDir)
		sourceSkillNames[skillName] = true
		sourceSkillDirs[skillName] = skillDir
	}

	fmt.Println("Validating skills...")
	results := validateSkills(paths)

	validSkills := make([]string, 0)
	for _, result := range results {
		if result.Valid {
			fmt.Printf("✅ %s\n", result.Path)
			validSkills = append(validSkills, filepath.Dir(result.Path))
		} else {
			fmt.Printf("⏭️  Skipping invalid skill: %s\n", result.Path)
			if result.SystemError != "" {
				fmt.Printf("   System error: %s\n", result.SystemError)
			}
			for _, ve := range result.ValidationErrors {
				fmt.Printf("   - %s\n", ve)
			}
		}
	}

	if len(validSkills) == 0 {
		return fmt.Errorf("no valid skills to sync")
	}

	// Sync only valid skills
	fmt.Printf("\n🚀 Syncing %d valid skills to %d locations...\n", len(validSkills), len(locations))

	for _, skillDir := range validSkills {
		skillName := filepath.Base(skillDir)

		for _, location := range locations {
			destPath := filepath.Join(location, skillName)

			if err := copyDir(skillDir, destPath); err != nil {
				return fmt.Errorf("failed to sync %s to %s: %w", skillName, location, err)
			}
		}

		fmt.Printf("✓ Synced %s to all locations\n", skillName)
	}

	// Cleanup: remove skills from destinations that no longer exist in source
	fmt.Println("\n🧹 Cleaning up removed skills...")
	for _, location := range locations {
		if err := cleanupRemovedSkills(location, sourceSkillNames); err != nil {
			return fmt.Errorf("failed to clean up %s: %w", location, err)
		}
	}

	return nil
}

type SkillValidation struct {
	Path             string
	Valid            bool
	SystemError      string
	ValidationErrors []string
}

func validateSkills(paths []string) []SkillValidation {
	resultsChan := make(chan SkillValidation, len(paths))
	var wg sync.WaitGroup

	for _, path := range paths {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()

			res := validateSkill(p)
			resultsChan <- res
		}(path)
	}

	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	var results []SkillValidation
	for result := range resultsChan {
		results = append(results, result)
	}

	return results
}

func validateSkill(path string) SkillValidation {
	var validation SkillValidation
	validation.Path = path

	// Critical 1: Check if file can be read
	content, err := os.ReadFile(path)
	if err != nil {
		validation.SystemError = fmt.Sprintf("failed to read file: %v", err)
		return validation
	}

	strContent := string(content)

	// Critical 2: Check for frontmatter delimiters
	if !strings.Contains(strContent, "---") {
		validation.ValidationErrors = append(validation.ValidationErrors, "missing frontmatter delimiters")
	}

	// Critical 3: Check for required name field
	if !strings.Contains(strContent, "name:") {
		validation.ValidationErrors = append(validation.ValidationErrors, "missing required field: name")
	}

	// Critical 4: Check for required description field
	if !strings.Contains(strContent, "description:") {
		validation.ValidationErrors = append(validation.ValidationErrors, "missing required field: description")
	}

	// Critical 5: Validate name format if present
	if strings.Contains(strContent, "name:") {
		nameStart := strings.Index(strContent, "name:") + 5
		nameEnd := strings.Index(strContent[nameStart:], "\n")
		if nameEnd == -1 {
			nameEnd = len(strContent) - nameStart
		}
		name := strings.TrimSpace(strContent[nameStart : nameStart+nameEnd])

		if len(name) < 1 || len(name) > 64 {
			validation.ValidationErrors = append(validation.ValidationErrors, "name must be 1-64 characters")
		}
		if strings.HasPrefix(name, "-") {
			validation.ValidationErrors = append(validation.ValidationErrors, "name cannot start with hyphen")
		}
		if strings.HasSuffix(name, "-") {
			validation.ValidationErrors = append(validation.ValidationErrors, "name cannot end with hyphen")
		}
	}

	validation.Valid = validation.SystemError == "" && len(validation.ValidationErrors) == 0
	return validation
}

func findSkillFiles(dir string) ([]string, error) {
	var files []string

	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && filepath.Base(path) == "SKILL.md" {
			files = append(files, path)
		}

		return nil
	})
	return files, err
}

func copyDir(src, dst string) error {
	// Remove existing destination
	if _, err := os.Stat(dst); err == nil {
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
	}

	// Create destination
	if err := os.MkdirAll(dst, 0755); err != nil {
		return err
	}

	// Copy all contents
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}

		destFile := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(destFile, info.Mode())
		}

		return copyFile(path, destFile)
	})
}

func cleanupRemovedSkills(location string, sourceSkills map[string]bool) error {
	ignoredDirs := map[string]bool{".system": true}

	entries, err := os.ReadDir(location)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		dirName := entry.Name()

		if ignoredDirs[dirName] {
			continue
		}

		if !sourceSkills[dirName] {
			skillPath := filepath.Join(location, dirName)
			if _, err := os.Stat(filepath.Join(skillPath, "SKILL.md")); err == nil {
				fmt.Printf("🗑️  Removing: %s\n", dirName)
				os.RemoveAll(skillPath)
			}
		}
	}

	return nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}
