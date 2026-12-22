package materials

import (
	"context"
	"errors"

	"lingoway/internal/models/users"

	"gorm.io/gorm"
)

// SharedMaterialOwnerEmail зарезервирован для материалов гостевого режима.
const SharedMaterialOwnerEmail = "shared-materials@lingoway.invalid"
const sharedOwnerMarker = "!login-disabled:shared-material-owner"

type userIDKey struct{}

// WithUserID передаёт проверенный middleware идентификатор. Воркер использует
// владельца из уже захваченной записи очереди. Клиент не задаёт его в JSON.
func WithUserID(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, userIDKey{}, userID)
}

func requestUserID(ctx context.Context) int64 {
	id, _ := ctx.Value(userIDKey{}).(int64)
	return id
}

// restrictOwner применяется и к чтению, и к выбору материала для генерации.
// Без JWT доступен только технический владелец, даже если известен чужой ID.
// При чтении гостевых записей не создаём пользователя и не берём блокировку.
func restrictOwner(db *gorm.DB, ownerColumn string) *gorm.DB {
	if id := requestUserID(db.Statement.Context); id > 0 {
		return db.Where(ownerColumn+" = ?", id)
	}
	guest := db.Session(&gorm.Session{NewDB: true}).Model(&users.User{}).
		Select("id").Where("lower(btrim(email)) = ? AND password_hash = ?", SharedMaterialOwnerEmail, sharedOwnerMarker)
	return db.Where(ownerColumn+" = (?)", guest)
}

// findOrCreateSharedMaterialOwner сохраняет обязательные связи с users без
// проверки отправителя. Все новые материалы общего режима имеют одного владельца.
// Блокировка до конца транзакции предотвращает создание двух служебных записей
// при одновременных запросах или запуске нескольких экземпляров приложения.
func findOrCreateSharedMaterialOwner(transaction *gorm.DB) (int64, error) {
	if err := transaction.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "materials:shared-owner").Error; err != nil {
		return 0, err
	}
	var sharedOwner users.User
	lookupErr := transaction.Where("lower(btrim(email)) = ?", SharedMaterialOwnerEmail).First(&sharedOwner).Error
	if lookupErr == nil {
		if sharedOwner.PasswordHash != sharedOwnerMarker {
			return 0, ErrMaterialPreparationUnavailable
		}
		return sharedOwner.ID, nil
	}
	if !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
		return 0, lookupErr
	}
	sharedOwner = users.User{
		Email: SharedMaterialOwnerEmail, Name: "Общие материалы", Role: users.RoleStudent,
		PasswordHash: sharedOwnerMarker,
	}
	if err := transaction.Create(&sharedOwner).Error; err != nil {
		return 0, err
	}
	return sharedOwner.ID, nil
}
