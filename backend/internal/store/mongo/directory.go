package mongo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	mgo "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// MahalDirectory reads ONLY the `mahals` and `admins` collections of MahalFlow.
// Pass a database handle backed by a read-only user (MAHALFLOW_*). It never writes.
type MahalDirectory struct {
	mahals, admins *mgo.Collection
}

func NewMahalDirectory(db *mgo.Database) *MahalDirectory {
	return &MahalDirectory{mahals: db.Collection("mahals"), admins: db.Collection("admins")}
}

func idString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bson.ObjectID:
		return x.Hex()
	default:
		return fmt.Sprint(x)
	}
}

func str(m bson.M, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func (d *MahalDirectory) Mahal(ctx context.Context, mahalID string) (*domain.MahalRef, error) {
	var m bson.M
	if err := d.mahals.FindOne(ctx, bson.M{"_id": mahalID}).Decode(&m); err != nil {
		return nil, mapErr(err)
	}
	approved := true
	if v, ok := m["approved"].(bool); ok {
		approved = v
	}
	return &domain.MahalRef{
		ID:         idString(m["_id"]),
		Name:       str(m, "name", "title"),
		City:       str(m, "city"),
		State:      str(m, "state"),
		AdminPhone: ports.Last10Digits(str(m, "admin_phone")),
		AdminName:  str(m, "admin_name"),
		Approved:   approved,
	}, nil
}

func (d *MahalDirectory) ListMahals(ctx context.Context) ([]domain.MahalRef, error) {
	cur, err := d.mahals.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var rows []bson.M
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	out := make([]domain.MahalRef, 0, len(rows))
	for _, m := range rows {
		id := idString(m["_id"])
		approved := true
		if v, ok := m["approved"].(bool); ok {
			approved = v
		}
		ref := domain.MahalRef{
			ID:         id,
			Name:       str(m, "name", "title"),
			City:       str(m, "city"),
			State:      str(m, "state"),
			AdminPhone: ports.Last10Digits(str(m, "admin_phone")),
			AdminName:  str(m, "admin_name"),
			Approved:   approved,
		}
		if ref.AdminPhone == "" {
			var ad bson.M
			if err := d.admins.FindOne(ctx, bson.M{"mahal_id": id, "role": bson.M{"$ne": "SUPER_ADMIN"}}).Decode(&ad); err == nil {
				ref.AdminPhone = ports.Last10Digits(str(ad, "phone"))
				if ref.AdminName == "" {
					ref.AdminName = str(ad, "name")
				}
			}
		}
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (d *MahalDirectory) CreateMahal(ctx context.Context, in ports.CreateMahalInput) (*domain.MahalRef, error) {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	id := "mahal-" + hex.EncodeToString(b)
	phone := ports.Last10Digits(in.AdminPhone)
	doc := bson.M{
		"_id":         id,
		"name":        in.Name,
		"city":        in.City,
		"state":       in.State,
		"admin_phone": phone,
		"admin_name":  in.AdminName,
		"approved":    true,
	}
	if _, err := d.mahals.InsertOne(ctx, doc); err != nil {
		return nil, mapErr(err)
	}
	if phone != "" {
		_, err := d.admins.InsertOne(ctx, bson.M{
			"_id":      "adm-" + hex.EncodeToString(b),
			"mahal_id": id,
			"phone":    phone,
			"name":     in.AdminName,
			"role":     "MAHAL_ADMIN",
		})
		if err != nil {
			return nil, mapErr(err)
		}
	}
	return &domain.MahalRef{
		ID: id, Name: in.Name, City: in.City, State: in.State,
		AdminPhone: phone, AdminName: in.AdminName, Approved: true,
	}, nil
}

func (d *MahalDirectory) UpdateMahal(ctx context.Context, id string, in ports.UpdateMahalInput) (*domain.MahalRef, error) {
	set := bson.M{}
	if in.Name != nil {
		set["name"] = *in.Name
	}
	if in.City != nil {
		set["city"] = *in.City
	}
	if in.State != nil {
		set["state"] = *in.State
	}
	if in.AdminPhone != nil {
		phone := ports.Last10Digits(*in.AdminPhone)
		set["admin_phone"] = phone
		adminSet := bson.M{"phone": phone, "mahal_id": id, "role": "MAHAL_ADMIN"}
		if in.AdminName != nil {
			adminSet["name"] = *in.AdminName
		}
		_, err := d.admins.UpdateOne(ctx, bson.M{"mahal_id": id, "role": bson.M{"$ne": "SUPER_ADMIN"}},
			bson.M{"$set": adminSet}, options.UpdateOne().SetUpsert(true))
		if err != nil {
			return nil, mapErr(err)
		}
	}
	if in.AdminName != nil {
		set["admin_name"] = *in.AdminName
		if in.AdminPhone == nil {
			_, _ = d.admins.UpdateOne(ctx, bson.M{"mahal_id": id, "role": bson.M{"$ne": "SUPER_ADMIN"}},
				bson.M{"$set": bson.M{"name": *in.AdminName}})
		}
	}
	if in.Approved != nil {
		set["approved"] = *in.Approved
	}
	if len(set) > 0 {
		res, err := d.mahals.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set})
		if err != nil {
			return nil, mapErr(err)
		}
		if res.MatchedCount == 0 {
			return nil, ports.ErrNotFound
		}
	}
	return d.Mahal(ctx, id)
}

// ResolveAdmin looks the admin up by Firebase UID. MahalFlow's admin model has no
// documented firebase uid field, so several likely names are tried defensively;
// an unmatched uid yields ErrNotFound (never a guess).
func (d *MahalDirectory) ResolveAdmin(ctx context.Context, firebaseUID string) (*domain.AdminRef, error) {
	if firebaseUID == "" {
		return nil, ports.ErrNotFound
	}
	var m bson.M
	err := d.admins.FindOne(ctx, bson.M{"$or": bson.A{
		bson.M{"firebase_uid": firebaseUID}, bson.M{"firebaseUid": firebaseUID}, bson.M{"uid": firebaseUID},
	}}).Decode(&m)
	if err != nil {
		return nil, mapErr(err)
	}
	mid := idString(m["mahal_id"])
	if mid == "" {
		return nil, ports.ErrNotFound
	}
	return &domain.AdminRef{FirebaseUID: firebaseUID, MahalID: mid, Name: str(m, "name")}, nil
}

// phoneRegex matches the 10 digits with optional non-digit separators and an
// optional 91/0 prefix, e.g. "+91 98765-43210". Results are re-verified in Go.
func phoneRegex(last10 string) string {
	parts := make([]string, 0, 10)
	for _, r := range last10 {
		parts = append(parts, string(r))
	}
	return `^\D*(?:(?:91|0)\D*)?` + strings.Join(parts, `\D*`) + `\D*$`
}

// ResolveAdminByPhone finds a MahalFlow admin by phone (last 10 digits). SUPER_ADMIN
// records are skipped; if several mahals match, the lowest mahal_id is returned.
func (d *MahalDirectory) ResolveAdminByPhone(ctx context.Context, phone string) (*domain.AdminRef, error) {
	key := ports.Last10Digits(phone)
	if key == "" {
		return nil, ports.ErrNotFound
	}
	cur, err := d.admins.Find(ctx, bson.M{"phone": bson.M{"$regex": phoneRegex(key)}})
	if err != nil {
		return nil, err
	}
	var rows []bson.M
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	var best *domain.AdminRef
	for _, m := range rows {
		if str(m, "role") == "SUPER_ADMIN" || ports.Last10Digits(str(m, "phone")) != key {
			continue
		}
		mid := idString(m["mahal_id"])
		if mid == "" {
			continue
		}
		if best == nil || mid < best.MahalID {
			best = &domain.AdminRef{MahalID: mid, Name: str(m, "name")}
		}
	}
	if best == nil {
		return nil, ports.ErrNotFound
	}
	return best, nil
}
