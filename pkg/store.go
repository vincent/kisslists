package pkg

import (
	"database/sql"
	"errors"
	"log"

	// sqlite
	_ "github.com/mattn/go-sqlite3"
)

// Item is a stored list item
type Item struct {
	ItemID    int64  `db:"itemId"      json:"itemId"`
	ListID    string `db:"listId"      json:"listId"`
	Text      string `db:"contentText" json:"text"`
	IsChecked bool   `db:"isChecked"   json:"isChecked"`
}

// Store is the storage backend
type Store interface {
	Bootstrap() error
	Find(listID string, itemID int64) *Item
	FindAll(listID string) []*Item
	Create(item *Item) *Item
	Update(item *Item) *Item
	Delete(listID string, itemID int64) error
	AllLists() []*Item
}

// SqliteStore is the SQLite storage implementation
type SqliteStore struct {
	DB *sql.DB
}

// NewStore returns a new store.
// Call .Bootstrap() to create the necessary tables.
func NewStore(db *sql.DB) Store {
	return &SqliteStore{
		DB: db,
	}
}

// Bootstrap creates the necessary tables if they don't exist.
func (store *SqliteStore) Bootstrap() error {
	stmt, err := store.DB.Prepare(`
		CREATE TABLE IF NOT EXISTS ListItems (
			itemId      INTEGER      PRIMARY KEY AUTOINCREMENT,
			listId      VARCHAR(128) NOT NULL,
			isChecked   TINYINT 	 DEFAULT 0,
			contentText TEXT
		) ;
		CREATE INDEX IF NOT EXISTS idx_list_item ON ListItems (listId, itemId);
		`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	if _, err = stmt.Exec(); err != nil {
		log.Println("created a new database")
	}
	return nil
}

// Find returns the item matching the given IDs
func (store *SqliteStore) Find(listID string, itemID int64) *Item {
	rows, err := store.DB.Query(
		`SELECT itemId, listId, isChecked, contentText FROM ListItems WHERE listId = ? AND itemId = ?`, listID, itemID)
	if err != nil {
		log.Println("Find query error:", err)
		return nil
	}
	defer rows.Close()
	items, err := store.selectItems(rows)
	if err != nil || len(items) != 1 {
		return nil
	}
	return items[0]
}

// FindAll returns all items matching the given list ID
func (store *SqliteStore) FindAll(listID string) []*Item {
	rows, err := store.DB.Query(
		`SELECT itemId, listId, isChecked, contentText FROM ListItems WHERE listId = ?`, listID)
	if err != nil {
		log.Println("FindAll query error:", err)
		return nil
	}
	defer rows.Close()
	items, _ := store.selectItems(rows)
	return items
}

// Create inserts (or updates) the given item.
func (store *SqliteStore) Create(item *Item) *Item {
	var exists *Item
	if item.ItemID == 0 && len(item.Text) == 0 {
		return nil
	}
	if item.ItemID > 0 {
		exists = store.Find(item.ListID, item.ItemID)
	} else {
		exists = store.getItemByText(item.ListID, item.Text)
	}
	if exists != nil {
		exists.IsChecked = item.IsChecked
		exists = store.Update(exists)
		return exists
	}
	stmt, err := store.DB.Prepare(`
		INSERT INTO 
			ListItems (listId, isChecked, contentText)
			   VALUES (?, ?, ?)`)
	if err != nil {
		log.Println("Create prepare error:", err)
		return nil
	}
	defer stmt.Close()
	res, err := stmt.Exec(item.ListID, item.IsChecked, item.Text)
	if err != nil {
		log.Println("Create exec error:", err)
		return nil
	}
	id, err := res.LastInsertId()
	if err != nil {
		log.Println("Create LastInsertId error:", err)
		return nil
	}
	return store.Find(item.ListID, id)
}

// Update saves changes to an existing item.
func (store *SqliteStore) Update(item *Item) *Item {
	stmt, err := store.DB.Prepare(`
		UPDATE ListItems SET isChecked = ? WHERE itemId = ?`)
	if err != nil {
		log.Println("Update prepare error:", err)
		return nil
	}
	defer stmt.Close()
	if _, err = stmt.Exec(item.IsChecked, item.ItemID); err != nil {
		log.Println("Update exec error:", err)
		return nil
	}
	return store.Find(item.ListID, item.ItemID)
}

// Delete removes the given item
func (store *SqliteStore) Delete(listID string, itemID int64) error {
	exists := store.Find(listID, itemID)
	if exists == nil {
		return errors.New("no such item")
	}
	stmt, err := store.DB.Prepare(`
		DELETE FROM ListItems WHERE itemId = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	if _, err = stmt.Exec(itemID); err != nil {
		return err
	}
	return nil
}

func (store *SqliteStore) getItemByText(listID string, contentText string) *Item {
	rows, err := store.DB.Query(
		`SELECT itemId, listId, isChecked, contentText FROM ListItems WHERE listId = ? AND contentText = ?`, listID, contentText)
	if err != nil {
		log.Println("getItemByText query error:", err)
		return nil
	}
	defer rows.Close()
	items, err := store.selectItems(rows)
	if err != nil || len(items) != 1 {
		return nil
	}
	return items[0]
}

func (store *SqliteStore) selectItems(rows *sql.Rows) ([]*Item, error) {
	result := []*Item{}

	var itemID int64
	var listID string
	var text string
	var isChecked bool

	for rows.Next() {
		err := rows.Scan(&itemID, &listID, &isChecked, &text)
		if err != nil {
			return result, err
		}

		result = append(result, &Item{
			ItemID:    itemID,
			ListID:    listID,
			Text:      text,
			IsChecked: isChecked,
		})
	}

	return result, nil
}

// AllLists returns one item per distinct listID.
func (store *SqliteStore) AllLists() []*Item {
	rows, err := store.DB.Query("SELECT DISTINCT listId FROM ListItems")
	if err != nil {
		log.Println("AllLists query error:", err)
		return nil
	}
	defer rows.Close()
	var lists []*Item
	var listID string
	for rows.Next() {
		err := rows.Scan(&listID)
		if err != nil {
			return nil
		}
		lists = append(lists, &Item{ListID: listID})
	}
	return lists
}
