package sqldump

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"sublink/database"

	"gorm.io/gorm/schema"
)

const nativeMySQLVersion = 3

// nextMySQLToken splits the comma-delimited literals or identifiers printed
// by the dump client. Escaped quotes and commas stay within their token.
func nextMySQLToken(input string, quote byte) (token, rest string, err error) {
	inQuote := false
	for i := 0; i < len(input); i++ {
		switch input[i] {
		case '\\':
			if inQuote && quote == '\'' {
				i++
			}
		case quote:
			if inQuote && i+1 < len(input) && input[i+1] == quote {
				i++
			} else {
				inQuote = !inQuote
			}
		case ',':
			if !inQuote {
				if strings.TrimSpace(input[i+1:]) == "" {
					return "", "", fmt.Errorf("MySQL SQL 字段列表末尾存在逗号")
				}
				return strings.TrimSpace(input[:i]), input[i+1:], nil
			}
		}
	}
	if inQuote || strings.TrimSpace(input) == "" {
		return "", "", fmt.Errorf("MySQL SQL 字段或数据值无效")
	}
	return strings.TrimSpace(input), "", nil
}

func decodeNativeMySQLRow(row string, fields []*schema.Field) ([]any, error) {
	params := make([]any, 0, len(fields))
	for _, field := range fields {
		token, rest, err := nextMySQLToken(row, '\'')
		if err != nil {
			return nil, err
		}
		row = rest
		// Native backups include all source columns. The application migration
		// only imports columns represented by the current models.
		if field == nil {
			continue
		}
		value, err := decodeNativeMySQLLiteral(token, field)
		if err != nil {
			return nil, fmt.Errorf("字段 %s 的 MySQL 备份值无效", field.DBName)
		}
		params = append(params, value)
	}
	if row != "" {
		return nil, fmt.Errorf("MySQL SQL 备份字段数量不符")
	}
	return params, nil
}

func decodeNativeMySQLLiteral(token string, field *schema.Field) (any, error) {
	if encoded, ok := strings.CutPrefix(token, "0x"); ok {
		if len(encoded)%2 != 0 {
			encoded = "0" + encoded
		}
		raw, err := hex.DecodeString(encoded)
		if field.DataType == schema.Bytes {
			return raw, err
		}
		return string(raw), err
	}
	if encoded, ok := strings.CutPrefix(token, "X'"); ok && strings.HasSuffix(encoded, "'") {
		return hex.DecodeString(strings.TrimSuffix(encoded, "'"))
	}
	token = strings.TrimPrefix(token, "_binary ")
	if strings.HasPrefix(token, "'") {
		value, err := decodeMySQLString(token)
		if err != nil {
			return nil, err
		}
		switch field.DataType {
		case schema.Bytes:
			return []byte(value), nil
		case schema.Time:
			// DATETIME(p) includes fractional seconds even for a zero timestamp.
			date, fraction, _ := strings.Cut(value, ".")
			if value == "0000-00-00" || (date == "0000-00-00 00:00:00" && strings.Trim(fraction, "0") == "") {
				return time.Time{}, nil
			}
			return time.Parse(dumpTimeLayout(database.DialectMySQL), value)
		default:
			return value, nil
		}
	}
	if token == "NULL" {
		return nil, nil
	}
	if v, err := strconv.ParseInt(token, 10, 64); err == nil {
		return v, nil
	}
	return strconv.ParseFloat(token, 64)
}

func decodeMySQLString(token string) (string, error) {
	if len(token) < 2 || token[len(token)-1] != '\'' {
		return "", fmt.Errorf("MySQL 字符串缺少闭合引号")
	}
	body := token[1 : len(token)-1]
	var value strings.Builder
	for i := 0; i < len(body); i++ {
		char := body[i]
		switch char {
		case '\'':
			if i+1 >= len(body) || body[i+1] != '\'' {
				return "", fmt.Errorf("MySQL 字符串中的引号无效")
			}
			i++
		case '\\':
			i++
			if i >= len(body) {
				return "", fmt.Errorf("MySQL 字符串中的转义无效")
			}
			char = body[i]
			switch char {
			case '0':
				char = 0
			case 'b':
				char = '\b'
			case 'n':
				char = '\n'
			case 'r':
				char = '\r'
			case 't':
				char = '\t'
			case 'Z':
				char = 26
			case '\\', '\'', '"':
			default:
				return "", fmt.Errorf("MySQL 字符串中存在不支持的转义")
			}
		}
		value.WriteByte(char)
	}
	return value.String(), nil
}
