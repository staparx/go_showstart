package main

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/staparx/go_showstart/config"
	"github.com/staparx/go_showstart/log"
	"github.com/staparx/go_showstart/vars"
	"go.uber.org/zap"
)

func main() {
	signalCtx, stopSignal := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignal()
	ctx, cancel := context.WithCancel(signalCtx)
	defer cancel()

	//初始化日志
	log.InitLogger()

	var err error

	vars.ShowPortal()

	//初始化时间地区
	vars.TimeLocal, err = time.LoadLocation(vars.TimeLoadLocation)
	if err != nil {
		log.Logger.Error("⚠️ 初始化时间地区失败，正在使用手动定义的时区信息", zap.Error(err))
		vars.TimeLocal = time.FixedZone("CST", 8*3600)
		log.Logger.Info("✅ 手动定义的时区信息成功！!")
	} else {
		log.Logger.Info(fmt.Sprintf("✅ 时间地区 %s 初始化成功！!", vars.TimeLoadLocation))
	}

	// 打印当前系统时间
	log.Logger.Info(fmt.Sprintf("⏰ 当前系统时间：%s", time.Now().Format("2006-01-02 15:04:05")))

	cfg, err := config.InitCfg()
	if err != nil {
		log.Logger.Error("❌ 配置信息读取失败：", zap.Error(err))
		return
	}
	log.Logger.Info("✅ 系统初始化配置完成！")
	log.Logger.Info(fmt.Sprintf("⚙️ 运行模式：%s；流程结束后保持进程：%t", cfg.System.Mode, cfg.System.KeepAlive))

	log.Logger.Info("👍开始进入到票务系统抢票流程！！！")
	validate := NewValidateService(ctx, cfg)
	buyTicketList, err := validate.ValidateSystem(ctx)
	if err != nil {
		log.Logger.Error("❌ 配置信息校验失败！！！", zap.Error(err))
		if cfg.System.KeepAlive {
			holdProcess(signalCtx)
		}
		return
	}
	if cfg.System.IsReadOnly() {
		log.Logger.Info("✅ read_only 模式完成：只读取活动、票档和库存字段")
		if cfg.System.KeepAlive {
			holdProcess(signalCtx)
		}
		return
	}
	if cfg.System.MaxOrders > 0 && len(buyTicketList) > cfg.System.MaxOrders {
		log.Logger.Info(fmt.Sprintf("⚠️ system.max_orders=%d，已限制本次最多处理%d个目标票档", cfg.System.MaxOrders, cfg.System.MaxOrders))
		buyTicketList = buyTicketList[:cfg.System.MaxOrders]
	}

	cancelCtx, cancel := context.WithCancel(ctx)
	for _, ticket := range buyTicketList {
		err = ConfirmOrder(cancelCtx, &OrderDetail{
			ActivityName: ticket.ActivityName,
			SessionName:  ticket.SessionName,
			Price:        ticket.Ticket.SellingPrice,
			ActivityID:   cfg.Ticket.ActivityId,
			GoodType:     ticket.Ticket.GoodType,
			TicketID:     ticket.Ticket.TicketID,
			StartTime:    ticket.Ticket.StartTime,
			SaleStatus:   ticket.Ticket.SaleStatus,
		}, cfg)
		if err != nil {
			log.Logger.Error("❌ 抢票初始化失败！！！", zap.Error(err))
			if cfg.System.KeepAlive {
				holdProcess(signalCtx)
			}
			return
		}
	}
	if cfg.System.IsDryRun() {
		log.Logger.Info("✅ dry_run 模式完成：未调用下单接口")
		if cfg.System.KeepAlive {
			holdProcess(signalCtx)
		}
		return
	}
	startCredentialMonitor(cancelCtx, cfg, cfg.Ticket.ActivityId)

	select {
	case order := <-channel:
		cancel()
		if order != nil && order.IsAlternate {
			log.Logger.Info("🎉候补订单已生成！请立即到订单页面确认并完成支付！！🎉")
		} else {
			log.Logger.Info("🎉抢票成功！赶紧去订单页面支付吧！！🎉")
		}
		// 下单成功，发送邮件提醒
		if cfg.SmtpEmail.Enable {
			subject := vars.GetEmailTitle()

			body := vars.GetEmailFormat(order.ActivityName, order.SessionName, order.Price)

			if err := sendEmail(subject, body, cfg); err != nil {
				log.Logger.Error("发送邮件失败：", zap.Error(err))
			} else {
				log.Logger.Info("下单成功，邮件已发送")
			}
		}
		if cfg.System.KeepAlive {
			holdProcess(signalCtx)
		}
	case Error := <-ErrorChannel:
		cancel()
		log.Logger.Error("❌ 抢票流程失败！！！", zap.Error(Error))
		// 下单失败，发送邮件提醒
		if cfg.SmtpEmail.Enable {
			subject := "抢票初始化失败，请查看错误，并及时处理重启程序！！！"

			body := fmt.Sprintf("错误信息：%s", Error.Error())

			if err := sendEmail(subject, body, cfg); err != nil {
				log.Logger.Error("发送邮件失败：", zap.Error(err))
			} else {
				log.Logger.Info("下单失败，邮件已发送")
			}
		}
		if cfg.System.KeepAlive {
			holdProcess(signalCtx)
		}
	case <-signalCtx.Done():
		log.Logger.Info("⚠️ 接收到关闭信号，程序关闭")
		cancel()
		return
	}
}

func holdProcess(ctx context.Context) {
	log.Logger.Info("ℹ️ 当前流程已暂停等待，程序保持运行；按 Ctrl+C 退出")
	<-ctx.Done()
	log.Logger.Info("⚠️ 接收到关闭信号，程序关闭")
}
