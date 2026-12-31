/*
Package goboot provides top-level service orchestration.
*/
package goboot

import (
	"errors"
	"fmt"
	"os"

	"github.com/it-timo/goboot/pkg/baseci"
	"github.com/it-timo/goboot/pkg/basedocker"
	"github.com/it-timo/goboot/pkg/basegovernance"
	"github.com/it-timo/goboot/pkg/baselint"
	"github.com/it-timo/goboot/pkg/baselocal"
	"github.com/it-timo/goboot/pkg/baselogger"
	"github.com/it-timo/goboot/pkg/baseproject"
	"github.com/it-timo/goboot/pkg/baserelease"
	"github.com/it-timo/goboot/pkg/basesupplychain"
	"github.com/it-timo/goboot/pkg/basetest"
	"github.com/it-timo/goboot/pkg/config"
	"github.com/it-timo/goboot/pkg/goboottypes"
	"github.com/rs/zerolog"
)

// GoBoot orchestrates service registration and execution for one scaffold run.
type GoBoot struct {
	cfg *config.GoBoot
	log zerolog.Logger

	// ServiceMgr manages service order and lifecycle.
	ServiceMgr *serviceManager
}

// NewGoBoot returns a GoBoot wired to the provided config.
func NewGoBoot(config *config.GoBoot) *GoBoot {
	return NewGoBootWithLogger(config, zerolog.Nop())
}

// NewGoBootWithLogger returns a GoBoot wired to the provided config and logger.
func NewGoBootWithLogger(config *config.GoBoot, logger zerolog.Logger) *GoBoot {
	return &GoBoot{
		cfg: config,
		log: logger,
		ServiceMgr: newServiceManager(
			config.ConfManager,
			logger.With().Str("subcomponent", "service_manager").Logger(),
			config.Parallelism,
		),
	}
}

// RegisterServices ensures target root exists and registers enabled services.
func (gb *GoBoot) RegisterServices() error {
	if gb.cfg.Services == nil {
		return errors.New("no services declared in config")
	}

	// Ensure target root exists.
	// #nosec G301 -- scaffold output directory uses goboot's standard DirPerm (0755).
	err := os.MkdirAll(gb.cfg.TargetPath, goboottypes.DirPerm)
	if err != nil {
		return fmt.Errorf("failed to create target directory: %w", err)
	}

	gb.log.Info().Str("target_path", gb.cfg.TargetPath).Msg("target directory ensured")

	err = gb.registerPreServices()
	if err != nil {
		return fmt.Errorf("failed to register pre services: %w", err)
	}

	err = gb.registerMainServices()
	if err != nil {
		return fmt.Errorf("failed to register main services: %w", err)
	}

	gb.log.Info().Msg("service registration completed")

	return nil
}

// RunServices executes registered services in manager-defined order.
func (gb *GoBoot) RunServices() error {
	gb.log.Info().Msg("starting service execution")

	return gb.ServiceMgr.runAll()
}

// registerPreServices registers services that other services depend on.
func (gb *GoBoot) registerPreServices() error {
	for _, meta := range gb.cfg.Services {
		if !meta.IsEnabled() {
			continue
		}

		switch meta.ID {
		case goboottypes.ServiceNameBaseCI:
			baseCI := baseci.NewBaseCI(gb.cfg.TargetPath)

			err := gb.ServiceMgr.register(baseCI)
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseCI, err)
			}
		case goboottypes.ServiceNameBaseLocal:
			baseLocal := baselocal.NewBaseLocal(gb.cfg.TargetPath)

			err := gb.ServiceMgr.register(baseLocal)
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseLocal, err)
			}
		default:
			// Ignore non-pre services here.
			continue
		}

		gb.log.Info().Str("service_id", meta.ID).Msg("pre service registered")
	}

	return nil
}

// registerMainServices registers all non-pre services.
//
//nolint:cyclop,funlen // Flat switch is preferred for explicit control and traceability.
func (gb *GoBoot) registerMainServices() error {
	for _, meta := range gb.cfg.Services {
		if !meta.IsEnabled() {
			continue
		}

		switch meta.ID {
		case goboottypes.ServiceNameBaseProject:
			err := gb.ServiceMgr.register(baseproject.NewBaseProject(gb.cfg.TargetPath))
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseProject, err)
			}
		case goboottypes.ServiceNameBaseLint:
			err := gb.ServiceMgr.register(baselint.NewBaseLint(gb.cfg.TargetPath))
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseLint, err)
			}
		case goboottypes.ServiceNameBaseLocal:
			// Registered earlier as a pre service.
			continue
		case goboottypes.ServiceNameBaseCI:
			// Registered earlier as a pre service.
			continue
		case goboottypes.ServiceNameBaseTest:
			err := gb.ServiceMgr.register(basetest.NewBaseTest(gb.cfg.TargetPath))
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseTest, err)
			}
		case goboottypes.ServiceNameBaseLogger:
			err := gb.ServiceMgr.register(baselogger.NewBaseLogger(gb.cfg.TargetPath))
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseLogger, err)
			}
		case goboottypes.ServiceNameBaseDocker:
			err := gb.ServiceMgr.register(basedocker.NewBaseDocker(gb.cfg.TargetPath))
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseDocker, err)
			}
		case goboottypes.ServiceNameBaseRelease:
			err := gb.ServiceMgr.register(baserelease.NewBaseRelease(gb.cfg.TargetPath))
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseRelease, err)
			}
		case goboottypes.ServiceNameBaseGovernance:
			err := gb.ServiceMgr.register(basegovernance.NewBaseGovernance(gb.cfg.TargetPath))
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseGovernance, err)
			}
		case goboottypes.ServiceNameBaseSupplyChain:
			err := gb.ServiceMgr.register(basesupplychain.NewBaseSupplyChain(gb.cfg.TargetPath))
			if err != nil {
				return fmt.Errorf("failed to register %s service: %w", goboottypes.ServiceNameBaseSupplyChain, err)
			}
		// Future services can be added here.
		default:
			return fmt.Errorf("unknown service ID: %s", meta.ID)
		}

		gb.log.Info().Str("service_id", meta.ID).Msg("service registered")
	}

	return nil
}
