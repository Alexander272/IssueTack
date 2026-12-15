package models

import (
	"io"

	"github.com/google/uuid"
)

// Статусы строки отчёта об импорте лицензий.
const (
	LicenseImportRowCreated = "created"
	LicenseImportRowFailed  = "failed"
)

// LicenseImportDTO — параметры импорта лицензий из файла. Realm приходит из
// заголовка запроса, актор — из сессии: файл не может назначить область или
// автора операций.
type LicenseImportDTO struct {
	RealmID  uuid.UUID
	FileName string
	File     io.Reader
	Actor    *Actor
}

// LicenseImportResult — итог импорта: сколько лицензий создано, сколько
// строк не прошло и почему (отчёт по строкам — часть результата).
type LicenseImportResult struct {
	Total   int                       `json:"total"`
	Created int                       `json:"created"`
	Failed  int                       `json:"failed"`
	Rows    []*LicenseImportRowResult `json:"rows"`
}

// LicenseImportRowResult — результат импорта одной строки файла.
type LicenseImportRowResult struct {
	// Row — номер строки в файле (как в Excel: первая строка данных — 2).
	Row int `json:"row"`
	// Name — название из файла (пусто, если не удалось прочитать).
	Name string `json:"name"`
	// Status — created или failed.
	Status string `json:"status"`
	// Error — причина отказа по строке (пусто у созданных).
	Error string `json:"error"`
	// Note — предупреждение: лицензия создана, но что-то перенесено не полностью
	// (часть назначений не создана, «занято» без списка держателей и т.п.).
	Note string `json:"note"`
	// LicenseID — идентификатор созданной лицензии.
	LicenseID *uuid.UUID `json:"licenseId"`
}
