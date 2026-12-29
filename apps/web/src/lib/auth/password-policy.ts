export type PasswordRule = {
  key: string;
  label: string;
  pass: boolean;
};

export const PASSWORD_POLICY_ERROR =
  "Kata sandi minimal 12 karakter dan wajib mengandung huruf besar (A–Z), huruf kecil (a–z), angka (0–9), serta simbol.";

export function evaluatePasswordStrength(pw: string) {
  const rules: PasswordRule[] = [
    { key: "len", label: "Minimal 12 karakter", pass: pw.length >= 12 },
    {
      key: "case",
      label: "Huruf besar & kecil (A–z)",
      pass: /[A-Z]/.test(pw) && /[a-z]/.test(pw),
    },
    { key: "digit", label: "Angka (0–9)", pass: /[0-9]/.test(pw) },
    { key: "symbol", label: "Simbol (!@#$%^&*)", pass: /[^A-Za-z0-9\s]/.test(pw) },
  ];
  const score = rules.filter((r) => r.pass).length;
  const allPassed = score === rules.length;
  return { rules, score, allPassed };
}

export function isStrongPassword(pw: string): boolean {
  return evaluatePasswordStrength(pw).allPassed;
}
