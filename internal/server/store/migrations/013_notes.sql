-- +goose Up
ALTER TABLE events ADD COLUMN text TEXT;
