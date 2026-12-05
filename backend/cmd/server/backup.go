package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/go-tab/go-tab/backend/database"
)

func runBackup(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/go_tab.db", "SQLite 数据库文件路径")
	outputPath := flags.String("output", "", "备份文件输出路径")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("backup 不接受位置参数")
	}
	if *outputPath == "" {
		return errors.New("backup 需要 -output 参数")
	}
	if err := database.BackupSQLite(*dbPath, *outputPath); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "数据库备份已创建并通过校验：%s\n", *outputPath)
	return nil
}

func runRestore(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/go_tab.db", "恢复目标 SQLite 数据库路径")
	inputPath := flags.String("input", "", "备份文件输入路径")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("restore 不接受位置参数")
	}
	if *inputPath == "" {
		return errors.New("restore 需要 -input 参数")
	}
	if err := database.RestoreSQLite(*inputPath, *dbPath); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "数据库已恢复并通过校验：%s\n", *dbPath)
	return nil
}
