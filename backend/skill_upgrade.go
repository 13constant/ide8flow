package backend

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

// Fingerprints of the unmodified first release, used by projects with the original 12 skills.
var originalKit = map[string]string{
	".agents/skills/html-css/SKILL.md":                 "32d7dfbe095237ea80ac02b0e7c8696fe03fae12027e1426c3a9eedc1b82c3c8",
	"AGENTS.md":                                        "5fda379ca8023e4d93f23c2b020bc79ebca94715b49733b45c48982a4591f97f",
	".agents/skills/accessibility/SKILL.md":            "64fe132d135ec761bced2273e2b62483cc49363a27f9a2cf7bc64100d4fd75e8",
	".agents/skills/commerce/SKILL.md":                 "59618d43fb1602ba752c940de31d9ceee79df240b75fce4140eefccd5a92a5bf",
	".agents/skills/dashboards/SKILL.md":               "e2c4570cbf3dbafd5d47b29050ac4f0b589ed198e7f88d584db7fd04e8dbd57b",
	".agents/skills/deep-research/SKILL.md":            "7b54d47c1938d8720fe6fcec93c83c1e0fa0e866330b3707ad5886fc4adf12cb",
	".agents/skills/design-system/SKILL.md":            "b478100a8fd745b8a885d1b6ad59afab4af1dcf95b7e3c62f20a183f74e60050",
	".agents/skills/forms-and-checkout/SKILL.md":       "2337d821e2ba4add5a5db202fc3dd64fa14b83a60a1882ffc07591ed36e511ac",
	".agents/skills/general/SKILL.md":                  "420a3e7772405a564036a5aff40f2228e8eb1e60b9e02ab767b7601e825898dc",
	".agents/skills/information-architecture/SKILL.md": "a3c43df09f2a55aebdc4e38119c8a1a958a012a96c7468a71b8bc1a593cf59e6",
	".agents/skills/prototyping/SKILL.md":              "3c3508982b3cab838e47a483731b460312adc8d27abc23bf409ccdd4782535ae",
	".agents/skills/responsive-layout/SKILL.md":        "909108d085d32d71048c6749049d4be8ec15e9b3adca9da7754cb210c2ab9f54",
	".agents/skills/search-and-filtering/SKILL.md":     "68cd0d121100815a2184f96b100cdb43e7231beae2a61500fcd49bbeb9e1c118",
	".agents/skills/web-design-review/SKILL.md":        "1416af3c7a5dcda60cb92675a0e300d78eb8368df8fee4909a57605cd4b2abea",
}

func kitDigest(content []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))))
}

// Update only the files supplied by ide8flow. A project may have custom guidance.
func installKitFile(root, name string, content []byte) error {
	path := filepath.Join(root, filepath.FromSlash(name))
	current, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return writeProjectArtifact(root, name, content)
	}
	if err != nil || bytes.Equal(current, content) {
		return err
	}
	if name == "AGENTS.md" {
		suffix := fmt.Sprintf("\n## Project ID\n\n`%s`\n", filepath.Base(root))
		current = bytes.TrimSuffix(current, []byte(suffix))
	}
	digest := kitDigest(current)
	const beforeSafety = "5f706e77a7b09a1771167965ff871296492cbbed2e472720e2db82993433aff9"
	const previousInstructions = "eaed5ede307a893f1c02e45e17cba9072a022dcf096c003a42857356b92d0279"
	// Update old branding only on an exact match with a shipped template.
	if digest != priorSkill[name] && digest != originalKit[name] && digest != preRenameKit[name] && !(name == "AGENTS.md" && (digest == previousInstructions || digest == beforeSafety)) {
		return nil
	}
	return writeProjectArtifact(root, name, content)
}

var priorSkill = map[string]string{
	"AGENTS.md":                                 "b7cfb72ed65ac2a886e8156e2a7d560b7b218c024ddfdaaf60b52dd5e86712cb",
	".agents/skills/deep-research/SKILL.md":     "0636ba4b66e2e724831098f9734c82b44a22f49a1ee2cf784e54c7f786d74e96",
	".agents/skills/web-design-review/SKILL.md": "9ed402e9b4a524fdb9688d3dce574be92a1d40077eee4b2a1a23ec71d659a8b0",
	".agents/skills/commerce/SKILL.md":          "d80085658ac437effa61b6b8f1561f617865c15c26b4244f300ae4a00f6c997b",
}

var preRenameKit = map[string]string{
	"AGENTS.md":                              "0fdd7a8c2a3a819472c04cd08b6cfee8ef7d4f0a9e6df03e0575c07b43ed5245",
	".agents/skills/read/SKILL.md":           "732cda5a6d9c9dc97722b0a9964196f98dca5a88ee954e08639b358b185a8c95",
	".agents/skills/operate/SKILL.md":        "58f4652ebbc6d143a4036df37b4875d370b54edf1491cba30d89aeae19055b76",
	".agents/skills/shape/SKILL.md":          "516602f61d4b5dd7c8de06578e34f35f1f986eec910c596354f32eb3d9dc2313",
	".agents/skills/persuade/SKILL.md":       "43ee20b27f3f286a230f4e60bb179903538a5d67fff19083aa5ba85984beaf90",
	".agents/skills/craft-floor/SKILL.md":    "d7eef5b277506dfed80c8f498ce3291d45ab4681fd0a64d30c49d1d12f48817c",
	".agents/skills/enhance-prompt/SKILL.md": "244cf28cdb9b027e5381cbacdd10e6bf908427b921ce17c6ca39d86f09cacf6d",
	".agents/skills/prototyping/SKILL.md":    "69f19dde88034b40327d85e736030ed781cb38a5e20a669a9aa7a040662f16d3",
	".agents/skills/html-css/SKILL.md":       "ba6ef0f661880667a839c3c22a47a992040cf9631ee1a49222304748d4d0e938",
}

func (a *app) prepareProjectDirectory(id string) error {
	root := filepath.Join(a.store.path+".projects", id)
	if err := installKitFile(root, "AGENTS.md", []byte(projectInstructions(project{ID: id}))); err != nil {
		return err
	}
	paths, err := kitFiles()
	if err != nil {
		return err
	}
	for _, path := range paths {
		content, err := agentKit.ReadFile(path)
		if err != nil {
			return err
		}
		if err := installKitFile(root, path, content); err != nil {
			return err
		}
	}
	return nil
}

// Called before the HTTP server starts.
func (a *app) refreshProjectKits() {
	ids, err := a.store.projectIDs()
	if err != nil {
		log.Printf("Project catalog: %v", err)
		return
	}
	for _, id := range ids {
		if !blockID.MatchString(id) {
			continue
		}
		root := filepath.Join(a.store.path+".projects", id)
		if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err != nil {
			continue
		}
		if err := a.prepareProjectDirectory(id); err != nil {
			log.Printf("Update project skills: %v", err)
		}
	}
}
