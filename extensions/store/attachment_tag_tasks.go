package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Attachment tag task states. A pending row is the only guard that authorizes a
// retry or an ignore; applied and ignored rows are terminal.
const (
	AttachmentTagTaskPending = "pending"
	AttachmentTagTaskApplied = "applied"
	AttachmentTagTaskIgnored = "ignored"
)

// maxAttachmentTagTaskReason bounds one stored failure reason.
const maxAttachmentTagTaskReason = 512

// AttachmentTagTask is one attachment whose native attachment tag still needs a
// decision. The extension stores only the queue state, never the tag itself.
type AttachmentTagTask struct {
	TenantID         uint64
	KnowledgeBaseID  string
	DocumentID       string
	ParentDocumentID string
	Status           string
	Error            string
}

func attachmentTagTaskReason(reason string) string {
	if len(reason) > maxAttachmentTagTaskReason {
		return reason[:maxAttachmentTagTaskReason]
	}
	return reason
}

// RecordAttachmentTagTasks queues or reopens the pending tag work of attachments
// whose attachment tag could not be applied while importing.
func (db *DB) RecordAttachmentTagTasks(ctx context.Context, tasks []AttachmentTagTask) error {
	for _, task := range tasks {
		if task.KnowledgeBaseID == "" || task.DocumentID == "" || task.ParentDocumentID == "" || task.Status != AttachmentTagTaskPending {
			return errors.New("invalid attachment tag task")
		}
	}
	if len(tasks) == 0 {
		return nil
	}
	now := time.Now().Unix()
	return db.Write(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO ext_attachment_tag_tasks(tenant_id,knowledge_base_id,document_id,parent_document_id,status,last_error,updated_at)
			VALUES(?,?,?,?,?,?,?)
			ON CONFLICT(tenant_id,knowledge_base_id,document_id) DO UPDATE SET
				parent_document_id=excluded.parent_document_id,status=excluded.status,
				last_error=excluded.last_error,updated_at=excluded.updated_at`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, task := range tasks {
			if _, err := stmt.ExecContext(ctx, fmt.Sprint(task.TenantID), task.KnowledgeBaseID, task.DocumentID,
				task.ParentDocumentID, task.Status, attachmentTagTaskReason(task.Error), now); err != nil {
				return err
			}
		}
		return nil
	})
}

// AttachmentTagTaskStatuses returns the tag task state of each requested attachment
// in one knowledge base. A missing row means no tag work was queued.
func (db *DB) AttachmentTagTaskStatuses(ctx context.Context, tenant uint64, kb string, ids []string) (map[string]string, error) {
	result := map[string]string{}
	if len(ids) == 0 {
		return result, nil
	}
	keys, _ := json.Marshal(ids)
	err := db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT document_id,status FROM ext_attachment_tag_tasks
			WHERE tenant_id=? AND knowledge_base_id=? AND document_id IN (SELECT value FROM json_each(?))`,
			fmt.Sprint(tenant), kb, string(keys))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var document, status string
			if err := rows.Scan(&document, &status); err != nil {
				return err
			}
			result[document] = status
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// AttachmentTagTask returns the current tag task of one attachment. A missing row
// yields the zero value so callers can treat it as no queued work.
func (db *DB) AttachmentTagTask(ctx context.Context, tenant uint64, kb, document string) (AttachmentTagTask, error) {
	var task AttachmentTagTask
	err := db.View(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT parent_document_id,status,last_error FROM ext_attachment_tag_tasks
			WHERE tenant_id=? AND knowledge_base_id=? AND document_id=?`, fmt.Sprint(tenant), kb, document).
			Scan(&task.ParentDocumentID, &task.Status, &task.Error)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return AttachmentTagTask{}, err
	}
	task.TenantID, task.KnowledgeBaseID, task.DocumentID = tenant, kb, document
	return task, nil
}

// ResolveAttachmentTagTask closes one pending tag task. It refuses to touch a row
// that is not pending so a repeated retry or ignore cannot rewrite a decision.
func (db *DB) ResolveAttachmentTagTask(ctx context.Context, tenant uint64, kb, document, status, reason string) error {
	if status != AttachmentTagTaskApplied && status != AttachmentTagTaskIgnored {
		return errors.New("invalid attachment tag task status")
	}
	return db.Write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE ext_attachment_tag_tasks SET status=?,last_error=?,updated_at=?
			WHERE tenant_id=? AND knowledge_base_id=? AND document_id=? AND status='pending'`,
			status, attachmentTagTaskReason(reason), time.Now().Unix(), fmt.Sprint(tenant), kb, document)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return ErrAttachmentConflict
		}
		return nil
	})
}

// SetAttachmentTagTaskError keeps a pending task pending and records why the last
// retry failed. A failed retry never closes the task.
func (db *DB) SetAttachmentTagTaskError(ctx context.Context, tenant uint64, kb, document, reason string) error {
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE ext_attachment_tag_tasks SET last_error=?,updated_at=?
			WHERE tenant_id=? AND knowledge_base_id=? AND document_id=? AND status='pending'`,
			attachmentTagTaskReason(reason), time.Now().Unix(), fmt.Sprint(tenant), kb, document)
		return err
	})
}
