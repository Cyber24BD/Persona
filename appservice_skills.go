package main

import (
	"persona/internal/app"
	"persona/internal/modules/skills"
)

// SkillsService exposes skills, progress logs, goals, resources and
// certificates to the Wails frontend.
type SkillsService struct {
	rt *app.Runtime
}

func NewSkillsService(rt *app.Runtime) *SkillsService {
	return &SkillsService{rt: rt}
}

func emitSkillChanged(action string, id int64) {
	emitChanged("skills", action, id)
}

// ListSkills returns skills matching the filter.
func (s *SkillsService) ListSkills(filter skills.SkillFilter) ([]skills.Skill, error) {
	return s.rt.Skills.ListSkills(filter)
}

// GetSkill returns one skill with logs, goals, resources, certificates and activity.
func (s *SkillsService) GetSkill(id int64) (skills.SkillDetail, error) {
	return s.rt.Skills.GetSkill(id)
}

// CreateSkill creates a skill.
func (s *SkillsService) CreateSkill(in skills.SkillInput) (skills.Skill, error) {
	sk, err := s.rt.Skills.CreateSkill(in)
	if err != nil {
		return skills.Skill{}, err
	}
	emitSkillChanged("created", sk.ID)
	return sk, nil
}

// UpdateSkill updates a skill.
func (s *SkillsService) UpdateSkill(in skills.SkillInput) (skills.Skill, error) {
	sk, err := s.rt.Skills.UpdateSkill(in)
	if err != nil {
		return skills.Skill{}, err
	}
	emitSkillChanged("updated", sk.ID)
	return sk, nil
}

// SetSkillArchived archives or restores a skill.
func (s *SkillsService) SetSkillArchived(id int64, archived bool) (skills.Skill, error) {
	sk, err := s.rt.Skills.SetSkillArchived(id, archived)
	if err != nil {
		return skills.Skill{}, err
	}
	emitSkillChanged("status", sk.ID)
	return sk, nil
}

// DeleteSkill deletes a skill and all of its related records.
func (s *SkillsService) DeleteSkill(id int64) error {
	if err := s.rt.Skills.DeleteSkill(id); err != nil {
		return err
	}
	emitSkillChanged("deleted", id)
	return nil
}

// --- Progress logs ---

// LogProgress records practice minutes and/or a progress change.
func (s *SkillsService) LogProgress(in skills.SkillLogInput) (skills.SkillLog, error) {
	l, err := s.rt.Skills.LogProgress(in)
	if err != nil {
		return skills.SkillLog{}, err
	}
	emitSkillChanged("logged", in.SkillID)
	return l, nil
}

// DeleteSkillLog removes a progress log and reverses its progress change.
func (s *SkillsService) DeleteSkillLog(id int64) error {
	if err := s.rt.Skills.DeleteSkillLog(id); err != nil {
		return err
	}
	emitSkillChanged("log_deleted", id)
	return nil
}

// --- Goals ---

func (s *SkillsService) CreateGoal(in skills.SkillGoalInput) (skills.SkillGoal, error) {
	g, err := s.rt.Skills.CreateGoal(in)
	if err != nil {
		return skills.SkillGoal{}, err
	}
	emitSkillChanged("goal_added", g.SkillID)
	return g, nil
}

func (s *SkillsService) UpdateGoal(in skills.SkillGoalInput) (skills.SkillGoal, error) {
	g, err := s.rt.Skills.UpdateGoal(in)
	if err != nil {
		return skills.SkillGoal{}, err
	}
	emitSkillChanged("goal_updated", g.SkillID)
	return g, nil
}

func (s *SkillsService) SetGoalDone(id int64, done bool) (skills.SkillGoal, error) {
	g, err := s.rt.Skills.SetGoalDone(id, done)
	if err != nil {
		return skills.SkillGoal{}, err
	}
	emitSkillChanged("goal_updated", g.SkillID)
	return g, nil
}

func (s *SkillsService) DeleteGoal(id int64) error {
	if err := s.rt.Skills.DeleteGoal(id); err != nil {
		return err
	}
	emitSkillChanged("goal_deleted", id)
	return nil
}

// --- Resources ---

func (s *SkillsService) CreateResource(in skills.SkillResourceInput) (skills.SkillResource, error) {
	r, err := s.rt.Skills.CreateResource(in)
	if err != nil {
		return skills.SkillResource{}, err
	}
	emitSkillChanged("resource_added", r.SkillID)
	return r, nil
}

func (s *SkillsService) UpdateResource(in skills.SkillResourceInput) (skills.SkillResource, error) {
	r, err := s.rt.Skills.UpdateResource(in)
	if err != nil {
		return skills.SkillResource{}, err
	}
	emitSkillChanged("resource_updated", r.SkillID)
	return r, nil
}

func (s *SkillsService) DeleteResource(id int64) error {
	if err := s.rt.Skills.DeleteResource(id); err != nil {
		return err
	}
	emitSkillChanged("resource_deleted", id)
	return nil
}

// --- Certificates ---

func (s *SkillsService) CreateCertificate(in skills.SkillCertificateInput) (skills.SkillCertificate, error) {
	c, err := s.rt.Skills.CreateCertificate(in)
	if err != nil {
		return skills.SkillCertificate{}, err
	}
	emitSkillChanged("certificate_added", c.SkillID)
	return c, nil
}

func (s *SkillsService) UpdateCertificate(in skills.SkillCertificateInput) (skills.SkillCertificate, error) {
	c, err := s.rt.Skills.UpdateCertificate(in)
	if err != nil {
		return skills.SkillCertificate{}, err
	}
	emitSkillChanged("certificate_updated", c.SkillID)
	return c, nil
}

func (s *SkillsService) DeleteCertificate(id int64) error {
	if err := s.rt.Skills.DeleteCertificate(id); err != nil {
		return err
	}
	emitSkillChanged("certificate_deleted", id)
	return nil
}

// SetCertificateAttachment uploads an image/PDF attachment for a certificate.
func (s *SkillsService) SetCertificateAttachment(certID int64, fileName, mime, contentBase64 string) (skills.SkillCertificate, error) {
	c, err := s.rt.Skills.SetCertificateAttachment(certID, fileName, mime, contentBase64)
	if err != nil {
		return skills.SkillCertificate{}, err
	}
	emitSkillChanged("certificate_file", c.SkillID)
	return c, nil
}

// GetCertificateAttachment returns attachment bytes for preview.
func (s *SkillsService) GetCertificateAttachment(certID int64) (skills.CertificateAttachmentData, error) {
	return s.rt.Skills.GetCertificateAttachment(certID)
}

// DeleteCertificateAttachment removes a certificate's attachment.
func (s *SkillsService) DeleteCertificateAttachment(certID int64) (skills.SkillCertificate, error) {
	c, err := s.rt.Skills.DeleteCertificateAttachment(certID)
	if err != nil {
		return skills.SkillCertificate{}, err
	}
	emitSkillChanged("certificate_file_removed", c.SkillID)
	return c, nil
}
