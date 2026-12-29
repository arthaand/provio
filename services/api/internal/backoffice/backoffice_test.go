package backoffice

import "testing"

func TestValidatePassword(t *testing.T) {
	for pw, ok := range map[string]bool{
		"@kA880428123": true,
		"Abcdefgh123!": true,
		"Abcdef1!":     false, // too short (<12)
		"abcdef12345!": false, // no upper case
		"ABCDEF12345!": false, // no lower case
		"Abcdefghij!!": false, // no digit
		"Abcdefghij12": false, // no special
		"Ab1!":         false, // too short
		"Abc def12 xy": false, // space is not a special character
	} {
		if got := ValidatePassword(pw) == nil; got != ok {
			t.Errorf("ValidatePassword(%q) ok=%v, want %v", pw, got, ok)
		}
	}
}

func TestAdminCanAccess(t *testing.T) {
	super := Admin{RoleCode: RoleSuperAdmin}
	support := Admin{RoleCode: "SUPPORT", Menus: []string{MenuTickets}}
	if !super.CanAccess(MenuRBAC) || !support.CanAccess(MenuTickets) || support.CanAccess(MenuRBAC) {
		t.Fatal("menu access rules broken")
	}
}

func TestSlugify(t *testing.T) {
	if got := slugify("  Cara Sinkron Stok Shopee & TikTok!  "); got != "cara-sinkron-stok-shopee-tiktok" {
		t.Fatalf("slugify = %q", got)
	}
}
