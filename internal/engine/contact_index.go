package engine

import (
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/openfabrica/mailfabrica/internal/mail"
	"github.com/openfabrica/mailfabrica/internal/protocol"
)

// indexedContact 将同一邮箱的多个检索词关联到一份联系人和实际往来权重。
type indexedContact struct {
	value mail.Contact
	terms []string
}

// betterContact 按最近往来、次数、手工联系人和邮箱稳定排序，不使用任意混合权重。
func betterContact(a, b *indexedContact) bool {
	if a.value.Last != b.value.Last {
		return a.value.Last > b.value.Last
	}
	if a.value.Count != b.value.Count {
		return a.value.Count > b.value.Count
	}
	if a.value.Manual != b.value.Manual {
		return a.value.Manual
	}
	return strings.ToLower(a.value.Email) < strings.ToLower(b.value.Email)
}

// contactIndex 按往来权重预排，每个邮箱只保留一条记录。
type contactIndex struct {
	revision uint64
	entries  []*indexedContact
}

// contactTerms 为完整邮箱、姓名词和邮箱各段建立前缀入口；中文姓名支持给定名入口。
func contactTerms(name, email string) []string {
	terms := map[string]bool{}
	add := func(value string) {
		value = strings.ToLower(strings.TrimSpace(value))
		if value != "" {
			terms[value] = true
		}
	}
	add(email)
	if at := strings.LastIndex(email, "@"); at >= 0 {
		add(email[:at])
		add(email[at+1:])
		add(email[at:])
	}
	add(name)
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		add(part)
		runes := []rune(part)
		if len(runes) <= 64 {
			for i, r := range runes {
				if unicode.Is(unicode.Han, r) {
					add(string(runes[i:]))
				}
			}
		}
	}
	for _, part := range strings.FieldsFunc(email, func(r rune) bool { return r == '@' || r == '.' || r == '_' || r == '-' || r == '+' }) {
		add(part)
	}
	result := []string{}
	for term := range terms {
		result = append(result, term)
	}
	sort.Strings(result)
	return result
}

// search 按排名扫描预处理的检索词，所有词都匹配才计入限额。
func (index *contactIndex) search(query string, limit int) []mail.Contact {
	words := strings.Fields(strings.ToLower(query))
	result := []mail.Contact{}
contacts:
	for _, entry := range index.entries {
		for _, word := range words {
			if !slices.ContainsFunc(entry.terms, func(term string) bool { return strings.HasPrefix(term, word) }) {
				continue contacts
			}
		}
		result = append(result, entry.value)
		if len(result) == limit {
			break
		}
	}
	return result
}

// buildContactIndex 合并地址簿与邮件往来；保留人工名称，避免对同一封邮件重复计数。
func buildContactIndex(revision uint64, saved []mail.Contact, accounts []mail.Account, messages []mail.Message) *contactIndex {
	entries := map[string]*indexedContact{}
	observed := map[string]uint32{}
	add := func(name, email string) *indexedContact {
		parsed, err := mail.ParseAddresses(email)
		if err != nil || len(parsed) != 1 {
			return nil
		}
		email = parsed[0].Email
		key := strings.ToLower(email)
		name = protocol.DecodeHeader(name)
		entry := entries[key]
		if entry == nil {
			entry = &indexedContact{value: mail.Contact{Name: name, Email: email}}
			entries[key] = entry
		} else if entry.value.Name == "" && name != "" {
			entry.value.Name = name
		}
		return entry
	}
	for _, contact := range saved {
		if entry := add(contact.Name, contact.Email); entry != nil {
			entry.value.Last = contact.Last
			entry.value.Count = contact.Count
			entry.value.Manual = contact.Manual
		}
	}
	for _, account := range accounts {
		add(account.Name, account.Email)
	}
	for _, message := range messages {
		seen := map[string]bool{}
		values := append([]mail.Address{message.From}, message.To...)
		values = append(values, message.CC...)
		for _, address := range values {
			entry := add(address.Name, address.Email)
			if entry == nil {
				continue
			}
			key := strings.ToLower(entry.value.Email)
			if seen[key] {
				continue
			}
			seen[key] = true
			observed[key]++
			if message.Date > entry.value.Last {
				entry.value.Last = message.Date
			}
		}
	}
	index := &contactIndex{revision: revision}
	for email, entry := range entries {
		if observed[email] > entry.value.Count {
			entry.value.Count = observed[email]
		}
		entry.terms = contactTerms(entry.value.Name, entry.value.Email)
		index.entries = append(index.entries, entry)
	}
	sort.Slice(index.entries, func(i, j int) bool { return betterContact(index.entries[i], index.entries[j]) })
	return index
}
