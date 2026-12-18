package users

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

const userDepartmentImportMaxRows = 5000

// userDeptImportColumns — алиасы заголовков файла импорта отделов.
var userDeptImportColumns = map[string][]string{
	"email":        {"email", "e-mail", "почта", "эл. почта"},
	"username":     {"username", "логин", "учетная запись"},
	"fio":          {"фио", "сотрудник", "пользователь", "фамилия и имя", "имя"},
	"department":   {"отдел", "подразделение"},
	"abbreviation": {"сокращение", "аббревиатура", "код"},
	"site":         {"площадка", "филиал", "место"},
}

func normalizeUserDeptHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "ё", "е")
	return strings.Join(strings.Fields(s), " ")
}

// ImportUserDepartments назначает отделы пользователям из файла (xlsx/csv):
// столбцы — сотрудник (email/логин/ФИО), отдел, опционально площадка.
// Отделы при необходимости создаются (с площадкой из файла, иначе — с
// площадкой пользователя). Строки с ошибками не откатывают остальные и
// возвращаются в Skipped с причиной.
func (s *Service) ImportUserDepartments(ctx context.Context, data []byte) (*models.UserDepartmentImportResult, error) {
	if s.departments == nil {
		return nil, fmt.Errorf("%w: назначение отдела недоступно", models.ErrInvalidInput)
	}
	rows, err := parseUserDepartmentImport(data)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &models.UserDepartmentImportResult{Skipped: []models.UserDepartmentSkipRow{}}, nil
	}
	if len(rows)-1 > userDepartmentImportMaxRows {
		return nil, fmt.Errorf("%w: в файле больше %d строк", models.ErrInvalidInput, userDepartmentImportMaxRows)
	}
	colIdx, err := userDepartmentImportHeader(rows[0])
	if err != nil {
		return nil, err
	}
	if len(rows) == 1 {
		return &models.UserDepartmentImportResult{Skipped: []models.UserDepartmentSkipRow{}}, nil
	}

	allUsers, err := s.repo.GetAll(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get users. error: %w", err)
	}
	byEmail := map[string]*models.UserData{}
	byUsername := map[string]*models.UserData{}
	byFIO := map[string][]*models.UserData{}
	for _, user := range allUsers {
		if user.Email != "" {
			byEmail[strings.ToLower(user.Email)] = user
		}
		if user.Username != "" {
			byUsername[strings.ToLower(user.Username)] = user
		}
		fio := strings.ToLower(models.PersonName(user.LastName, user.FirstName))
		if fio != "" {
			byFIO[fio] = append(byFIO[fio], user)
		}
	}

	sitesByName := map[string]uuid.UUID{}
	if s.sites != nil {
		sites, siteErr := s.sites.Get(ctx, &models.GetSitesDTO{IncludeHidden: true})
		if siteErr != nil {
			return nil, fmt.Errorf("failed to get sites. error: %w", siteErr)
		}
		for _, site := range sites {
			key := strings.ToLower(strings.TrimSpace(site.Name))
			if _, exists := sitesByName[key]; !exists {
				sitesByName[key] = site.ID
			}
		}
	}

	existingDepartments, err := s.departments.Get(ctx, &models.GetDepartmentsDTO{})
	if err != nil {
		return nil, fmt.Errorf("failed to get departments. error: %w", err)
	}
	deptKey := func(name string, siteID *uuid.UUID) string {
		sitePart := ""
		if siteID != nil {
			sitePart = siteID.String()
		}
		return strings.ToLower(strings.TrimSpace(name)) + "|" + sitePart
	}
	deptByKey := map[string]*models.Department{}
	deptByAbbr := map[string]*models.Department{}
	for _, dept := range existingDepartments {
		deptByKey[deptKey(dept.Name, dept.SiteID)] = dept
		if dept.Abbreviation != "" {
			deptByAbbr[deptKey(dept.Abbreviation, dept.SiteID)] = dept
		}
	}

	result := &models.UserDepartmentImportResult{Skipped: []models.UserDepartmentSkipRow{}}
	assignByDept := map[uuid.UUID][]uuid.UUID{}

	cell := func(row []string, key string) string {
		idx, ok := colIdx[key]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	for i, row := range rows[1:] {
		rowNum := i + 2
		skip := func(reason string) {
			result.Skipped = append(result.Skipped, models.UserDepartmentSkipRow{Row: rowNum, Reason: reason})
		}
		empty := true
		for _, value := range row {
			if strings.TrimSpace(value) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}

		user, resolveErr := resolveImportUser(row, colIdx, byEmail, byUsername, byFIO)
		if resolveErr != "" {
			skip(resolveErr)
			continue
		}
		deptName := cell(row, "department")
		if deptName == "" {
			skip("не указан отдел")
			continue
		}

		var siteID *uuid.UUID
		if siteName := cell(row, "site"); siteName != "" {
			found, ok := sitesByName[strings.ToLower(siteName)]
			if !ok {
				skip("площадка не найдена: " + siteName)
				continue
			}
			siteID = &found
		} else if user.SiteID != nil {
			if parsed, parseErr := uuid.Parse(*user.SiteID); parseErr == nil {
				siteID = &parsed
			}
		}

		// Отделы в файлах пишут то полным названием, то сокращением («ОП») —
		// сначала полное, затем сокращение; площадка — сначала точная, затем
		// общий отдел без площадки.
		findDept := func(value string) *models.Department {
			if dept, ok := deptByKey[deptKey(value, siteID)]; ok {
				return dept
			}
			if dept, ok := deptByAbbr[deptKey(value, siteID)]; ok {
				return dept
			}
			if siteID != nil {
				if dept, ok := deptByKey[deptKey(value, nil)]; ok {
					return dept
				}
				return deptByAbbr[deptKey(value, nil)]
			}
			return nil
		}
		dept := findDept(deptName)
		exists := dept != nil
		if !exists {
			dto := &models.DepartmentDTO{SiteID: siteID, Name: deptName, Abbreviation: cell(row, "abbreviation")}
			if err := s.departments.Create(ctx, dto); err != nil {
				return nil, fmt.Errorf("failed to create department. error: %w", err)
			}
			if dto.ID == nil {
				return nil, fmt.Errorf("failed to create department. error: %w", models.ErrInvalidInput)
			}
			dept = &models.Department{ID: *dto.ID, SiteID: siteID, Name: deptName, Abbreviation: dto.Abbreviation}
			deptByKey[deptKey(deptName, siteID)] = dept
			if dept.Abbreviation != "" {
				deptByAbbr[deptKey(dept.Abbreviation, siteID)] = dept
			}
			result.CreatedDepartments++
		} else if dept.Abbreviation == "" {
			// Файл дал сокращение для существующего отдела — дописываем его.
			if abbr := cell(row, "abbreviation"); abbr != "" {
				deptID := dept.ID
				if err := s.departments.Update(ctx, &models.DepartmentDTO{ID: &deptID, SiteID: dept.SiteID, Name: dept.Name, Abbreviation: abbr}); err != nil {
					return nil, fmt.Errorf("failed to update department abbreviation. error: %w", err)
				}
				dept.Abbreviation = abbr
				deptByAbbr[deptKey(abbr, siteID)] = dept
			}
		}

		if dept.SiteID != nil && user.SiteID != nil {
			userSiteID, parseErr := uuid.Parse(*user.SiteID)
			if parseErr != nil || userSiteID != *dept.SiteID {
				skip("отдел относится к другой площадке")
				continue
			}
		}
		assignByDept[dept.ID] = append(assignByDept[dept.ID], user.ID)
	}

	for deptID, userIDs := range assignByDept {
		updated, err := s.repo.SetDepartmentForIDs(ctx, userIDs, &deptID)
		if err != nil {
			return nil, fmt.Errorf("failed to assign departments. error: %w", err)
		}
		result.Assigned += updated
	}
	return result, nil
}

func resolveImportUser(
	row []string,
	colIdx map[string]int,
	byEmail, byUsername map[string]*models.UserData,
	byFIO map[string][]*models.UserData,
) (*models.UserData, string) {
	cell := func(key string) string {
		idx, ok := colIdx[key]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}
	if email := cell("email"); email != "" {
		if user, ok := byEmail[strings.ToLower(email)]; ok {
			return user, ""
		}
		return nil, "пользователь с email не найден: " + email
	}
	if username := cell("username"); username != "" {
		if user, ok := byUsername[strings.ToLower(username)]; ok {
			return user, ""
		}
		return nil, "пользователь с логином не найден: " + username
	}
	if fio := cell("fio"); fio != "" {
		matches := byFIO[strings.ToLower(fio)]
		if len(matches) == 0 {
			return nil, "пользователь с ФИО не найден: " + fio
		}
		if len(matches) > 1 {
			return nil, "несколько пользователей с ФИО «" + fio + "»: уточните email или логин"
		}
		return matches[0], ""
	}
	return nil, "не указаны сотрудник (email, логин или ФИО)"
}

func userDepartmentImportHeader(header []string) (map[string]int, error) {
	aliases := map[string]string{}
	for key, names := range userDeptImportColumns {
		for _, name := range names {
			aliases[normalizeUserDeptHeader(name)] = key
		}
	}
	idx := map[string]int{}
	for i, title := range header {
		key, ok := aliases[normalizeUserDeptHeader(title)]
		if !ok {
			continue
		}
		if _, exists := idx[key]; !exists {
			idx[key] = i
		}
	}
	if _, ok := idx["department"]; !ok {
		return nil, fmt.Errorf("%w: в файле нет столбца «Отдел»", models.ErrInvalidInput)
	}
	if _, hasEmail := idx["email"]; !hasEmail {
		if _, hasUsername := idx["username"]; !hasUsername {
			if _, hasFIO := idx["fio"]; !hasFIO {
				return nil, fmt.Errorf("%w: в файле нет столбца сотрудника (Email, Логин или ФИО)", models.ErrInvalidInput)
			}
		}
	}
	return idx, nil
}

// parseUserDepartmentImport читает xlsx (по сигнатуре PK) или csv (utf-8/cp1251).
func parseUserDepartmentImport(data []byte) ([][]string, error) {
	if len(data) >= 2 && data[0] == 'P' && data[1] == 'K' {
		file, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: не удалось прочитать xlsx: %v", models.ErrInvalidInput, err)
		}
		defer file.Close()
		for _, name := range file.GetSheetList() {
			rows, err := file.GetRows(name)
			if err != nil {
				continue
			}
			if len(rows) > 0 {
				return rows, nil
			}
		}
		return nil, fmt.Errorf("%w: в книге нет ни одного листа с данными", models.ErrInvalidInput)
	}

	text, err := decodeUserDepartmentImportText(data)
	if err != nil {
		return nil, err
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	reader.Comma = detectUserDepartmentDelimiter(text)
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%w: не удалось прочитать csv: %v", models.ErrInvalidInput, err)
	}
	return rows, nil
}

func decodeUserDepartmentImportText(data []byte) (string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(data) {
		return string(data), nil
	}
	decoded, _, err := transform.Bytes(charmap.Windows1251.NewDecoder(), data)
	if err != nil {
		return "", fmt.Errorf("%w: не удалось определить кодировку файла", models.ErrInvalidInput)
	}
	return string(decoded), nil
}

func detectUserDepartmentDelimiter(text string) rune {
	line := text
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		line = text[:idx]
	}
	best, bestCount := ';', 0
	for _, candidate := range []rune{';', ',', '\t', '|'} {
		if count := strings.Count(line, string(candidate)); count > bestCount {
			best, bestCount = candidate, count
		}
	}
	return best
}
