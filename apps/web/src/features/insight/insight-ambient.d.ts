import "jspdf";

declare module "jspdf" {
  interface jsPDF {
    lastAutoTable?: { finalY: number };
    getNumberOfPages?: () => number;
  }
}

declare module "react-simple-maps";
