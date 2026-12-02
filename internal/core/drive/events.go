/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/stream"
)

// publishFileCreated tells the connections of an account that a file was made.
//
// The upstream backend publishes the change on the channel of the drive of the
// account, and on the main channel of the account.
func publishFileCreated(file *sqlc.DriveFile) {
	packed, err := Pack(file, PackOptions{Self: true})
	if err != nil {
		return
	}

	publishDrive(deref(file.UserID), stream.EventFileCreated, packed)
	publishMain(deref(file.UserID), stream.EventDriveFileCreated, packed)
}

// publishFileUpdated tells the connections of an account that a file changed.
func publishFileUpdated(file *sqlc.DriveFile) {
	packed, err := Pack(file, PackOptions{Self: true})
	if err != nil {
		return
	}

	publishDrive(deref(file.UserID), stream.EventFileUpdated, packed)
}

// publishFileDeleted tells the connections of an account that a file was
// thrown away.
func publishFileDeleted(file *sqlc.DriveFile) {
	publishDrive(deref(file.UserID), stream.EventFileDeleted, file.ID)
}

// publishFolderCreated tells the connections of an account that a folder was
// made.
func publishFolderCreated(folder *sqlc.DriveFolder, packed any) {
	publishDrive(deref(folder.UserID), stream.EventFolderCreated, packed)
}

// publishFolderUpdated tells the connections of an account that a folder
// changed.
func publishFolderUpdated(folder *sqlc.DriveFolder, packed any) {
	publishDrive(deref(folder.UserID), stream.EventFolderUpdated, packed)
}

// publishFolderDeleted tells the connections of an account that a folder was
// thrown away.
func publishFolderDeleted(folder *sqlc.DriveFolder) {
	publishDrive(deref(folder.UserID), stream.EventFolderDeleted, folder.ID)
}

// publishDrive announces a change of the drive of an account.
func publishDrive(userID, eventType string, body any) {
	if userID == "" {
		return
	}

	stream.Default.Publish(stream.Event{
		Type: "driveStream",
		Body: stream.DriveStreamEvent{
			UserID: userID,
			Type:   eventType,
			Body:   body,
		},
	})
}

// publishMain announces an event of the main channel to an account.
func publishMain(userID, eventType string, body any) {
	if userID == "" {
		return
	}

	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   eventType,
			Body:   body,
		},
	})
}
