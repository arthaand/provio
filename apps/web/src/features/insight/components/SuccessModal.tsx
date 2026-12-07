"use client";
import React, { useEffect, useState } from 'react';

type ConfettiParticle = {
  id: number;
  x: number;
  size: number;
  color: string;
  shape: string;
  delay: number;
  duration: number;
  rotation: number;
};

export default function SuccessModal({
  isOpen,
  onClose,
  title,
  message,
  buttonText,
}: {
  isOpen: boolean;
  onClose?: () => void;
  title?: string;
  message?: string;
  buttonText?: string;
}) {
  const [show, setShow] = useState(false);
  const [confetti, setConfetti] = useState<ConfettiParticle[]>([]);

  useEffect(() => {
    if (isOpen) {
      setShow(true);
      // Generate 50 confetti particles
      const particles = Array.from({ length: 50 }).map((_, i) => ({
        id: i,
        x: Math.random() * 100, // random start horizontal position
        size: Math.random() * 8 + 6, // 6px to 14px
        color: ["#3b82f6", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6", "#ec4899", "#06b6d4"][
          Math.floor(Math.random() * 7)
        ],
        shape: Math.random() > 0.5 ? "circle" : "square",
        delay: Math.random() * 0.5, // 0s to 0.5s delay
        duration: Math.random() * 1.5 + 2.5, // 2.5s to 4s duration
        rotation: Math.random() * 360,
      }));
      setConfetti(particles);
    } else {
      setShow(false);
      setConfetti([]);
    }
  }, [isOpen]);

  if (!isOpen) return null;

  return (
    <div className={`modal-overlay ${show ? 'show' : ''}`}>
      {/* Screen-wide Confetti Canvas */}
      {confetti.map((c) => (
        <div
          key={c.id}
          className={`confetti-particle ${c.shape}`}
          style={{
            left: `${c.x}%`,
            width: `${c.size}px`,
            height: `${c.shape === "circle" ? c.size : c.size * 0.6}px`,
            backgroundColor: c.color,
            animationDelay: `${c.delay}s`,
            animationDuration: `${c.duration}s`,
            transform: `rotate(${c.rotation}deg)`,
          }}
        />
      ))}

      {/* Main Success Dialog Card */}
      <div className={`success-dialog-card ${show ? 'scale-in' : ''}`}>
        {/* Animated Background Glow */}
        <div className="glow-bg"></div>

        {/* Bouncing Success Icon with pulses */}
        <div className="icon-wrapper">
          <div className="pulse-ring ring-1"></div>
          <div className="pulse-ring ring-2"></div>
          <div className="success-icon-box">
            <svg width="36" height="36" viewBox="0 0 24 24" fill="none" stroke="white" strokeWidth="4" strokeLinecap="round" strokeLinejoin="round" className="checkmark-svg">
              <polyline points="20 6 9 17 4 12"></polyline>
            </svg>
          </div>
        </div>

        <h2 className="title-gradient" onClick={onClose}>
          {title || "Pembayaran Berhasil! 🎉"}
        </h2>

        <p className="success-message">
          {message || "Langganan paket Anda telah aktif. Nikmati semua fitur premium baru Anda sekarang!"}
        </p>

        <button onClick={onClose} className="celebrate-btn">
          {buttonText || "Mulai Sekarang →"}
        </button>

        {/* Decorative Floating Sparkles */}
        {[...Array(6)].map((_, i) => (
          <div key={i} className={`sparkle-dot sparkle-${i}`}></div>
        ))}
      </div>

      <style jsx>{`
        .modal-overlay {
          position: fixed;
          top: 0;
          left: 0;
          right: 0;
          bottom: 0;
          z-index: 10000;
          display: flex;
          align-items: center;
          justify-content: center;
          padding: 20px;
          background-color: rgba(15, 23, 42, 0.85);
          backdrop-filter: blur(12px);
          opacity: 0;
          transition: opacity 0.3s ease;
          overflow: hidden;
        }
        .modal-overlay.show {
          opacity: 1;
        }
        
        /* Confetti Animation */
        @keyframes confetti-fall {
          0% {
            transform: translateY(-20px) rotate(0deg);
            opacity: 1;
          }
          80% {
            opacity: 1;
          }
          100% {
            transform: translateY(110vh) rotate(720deg);
            opacity: 0;
          }
        }
        .confetti-particle {
          position: absolute;
          top: -20px;
          border-radius: 2px;
          pointer-events: none;
          animation-name: confetti-fall;
          animation-timing-function: cubic-bezier(0.25, 0.46, 0.45, 0.94);
          animation-fill-mode: forwards;
        }
        .confetti-particle.circle {
          border-radius: 50%;
        }

        /* Card Container */
        .success-dialog-card {
          background: rgba(255, 255, 255, 0.9);
          backdrop-filter: blur(24px);
          -webkit-backdrop-filter: blur(24px);
          border: 1px solid rgba(255, 255, 255, 0.7);
          border-radius: 32px;
          width: 100%;
          max-width: 440px;
          padding: 48px 36px;
          text-align: center;
          box-shadow: 0 40px 80px -15px rgba(15, 23, 42, 0.25), 0 0 40px rgba(16, 185, 129, 0.05);
          position: relative;
          overflow: hidden;
          display: flex;
          flex-direction: column;
          align-items: center;
          transform: scale(0.9) translateY(30px);
          transition: all 0.5s cubic-bezier(0.34, 1.56, 0.64, 1);
        }
        .success-dialog-card.scale-in {
          transform: scale(1) translateY(0);
        }

        .glow-bg {
          position: absolute;
          top: -100px;
          left: -100px;
          width: 250px;
          height: 250px;
          background: radial-gradient(circle, rgba(16, 185, 129, 0.12) 0%, rgba(255,255,255,0) 70%);
          border-radius: 50%;
          pointer-events: none;
        }

        /* Success Icon */
        .icon-wrapper {
          position: relative;
          width: 100px;
          height: 100px;
          margin-bottom: 28px;
          display: flex;
          align-items: center;
          justify-content: center;
        }
        .success-icon-box {
          width: 76px;
          height: 76px;
          background: linear-gradient(135deg, #10b981 0%, #059669 100%);
          border-radius: 50%;
          display: flex;
          align-items: center;
          justify-content: center;
          box-shadow: 0 10px 25px rgba(16, 185, 129, 0.35);
          z-index: 2;
          animation: bounceIn 0.8s cubic-bezier(0.175, 0.885, 0.32, 1.275) both;
        }
        .checkmark-svg {
          animation: drawCheck 0.6s ease-out 0.3s both;
        }
        .pulse-ring {
          position: absolute;
          width: 100%;
          height: 100%;
          border-radius: 50%;
          border: 2px solid #10b981;
          opacity: 0;
          z-index: 1;
        }
        .ring-1 {
          animation: pulse 2s cubic-bezier(0.215, 0.61, 0.355, 1) infinite;
        }
        .ring-2 {
          animation: pulse 2s cubic-bezier(0.215, 0.61, 0.355, 1) infinite 0.7s;
        }

        /* Header Title */
        .title-gradient {
          font-size: 26px;
          font-weight: 900;
          background: linear-gradient(135deg, #10b981 0%, #059669 50%, #2563eb 100%);
          -webkit-background-clip: text;
          -webkit-text-fill-color: transparent;
          margin-bottom: 14px;
          letter-spacing: -0.02em;
          line-height: 1.2;
          cursor: pointer;
        }

        /* Message Text */
        .success-message {
          font-size: 15px;
          color: #475569;
          line-height: 1.6;
          margin-bottom: 36px;
          font-weight: 500;
        }

        /* Interactive Action Button */
        .celebrate-btn {
          width: 100%;
          padding: 16px;
          background: linear-gradient(135deg, #10b981 0%, #059669 100%);
          color: white;
          border: none;
          border-radius: 14px;
          font-size: 16px;
          font-weight: 800;
          cursor: pointer;
          box-shadow: 0 10px 25px -5px rgba(16, 185, 129, 0.35);
          transition: all 0.25s cubic-bezier(0.4, 0, 0.2, 1);
          display: flex;
          align-items: center;
          justify-content: center;
          gap: 8px;
        }
        .celebrate-btn:hover {
          transform: translateY(-2px);
          box-shadow: 0 15px 30px -5px rgba(16, 185, 129, 0.45);
          background: linear-gradient(135deg, #059669 0%, #047857 100%);
        }
        .celebrate-btn:active {
          transform: translateY(0);
        }

        /* Floating sparkles decoration */
        .sparkle-dot {
          position: absolute;
          width: 6px;
          height: 6px;
          border-radius: 50%;
          opacity: 0.3;
          pointer-events: none;
        }
        .sparkle-0 { top: 15%; left: 10%; background: #3b82f6; animation: floatSparkle 4s infinite ease-in-out; }
        .sparkle-1 { top: 25%; right: 8%; background: #f59e0b; animation: floatSparkle 5s infinite ease-in-out 1s; }
        .sparkle-2 { bottom: 40%; left: 6%; background: #ec4899; animation: floatSparkle 6s infinite ease-in-out 0.5s; }
        .sparkle-3 { bottom: 20%; right: 12%; background: #10b981; animation: floatSparkle 3s infinite ease-in-out 1.5s; }
        .sparkle-4 { top: 60%; right: 5%; background: #8b5cf6; animation: floatSparkle 4.5s infinite ease-in-out; }
        .sparkle-5 { bottom: 10%; left: 20%; background: #ef4444; animation: floatSparkle 5.5s infinite ease-in-out 2s; }

        /* Keyframes Animations */
        @keyframes bounceIn {
          0% { transform: scale(0.3); opacity: 0; }
          50% { transform: scale(1.05); opacity: 0.8; }
          70% { transform: scale(0.9); }
          100% { transform: scale(1); opacity: 1; }
        }
        @keyframes drawCheck {
          0% { stroke-dasharray: 50; stroke-dashoffset: 50; }
          100% { stroke-dasharray: 50; stroke-dashoffset: 0; }
        }
        @keyframes pulse {
          0% { transform: scale(0.8); opacity: 0.5; }
          100% { transform: scale(1.4); opacity: 0; }
        }
        @keyframes floatSparkle {
          0%, 100% { transform: translateY(0) scale(1); }
          50% { transform: translateY(-15px) scale(1.2); }
        }
      `}</style>
    </div>
  );
}
