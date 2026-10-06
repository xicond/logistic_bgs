import json
import os
import re
import sys
from datetime import datetime
import pdfplumber
import pytesseract
from PIL import Image, ImageEnhance

def clean_ocr_text(text: str) -> str:
    """Fix common OCR misrecognitions for table rates and labels."""
    t = text.replace('\r', '')
    # Normalize unicode hyphens/dashes
    t = t.replace('—', '-').replace('–', '-')
    # Fix K gs -> Kgs
    t = re.sub(r'(\d+)\s*K\s+gs', r'\1Kgs', t, flags=re.IGNORECASE)
    t = re.sub(r'(\d+)\s*Kgs', r'\1Kgs', t, flags=re.IGNORECASE)
    t = re.sub(r'(\d+)\s*Kg\b', r'\1Kg', t, flags=re.IGNORECASE)
    # Fix spaces inside weight digits e.g. "1 00Kg" -> "100Kg"
    t = re.sub(r'(\d)\s+(\d{2,})\s*Kg', r'\1\2Kg', t, flags=re.IGNORECASE)
    t = re.sub(r'1\s+00\s*Kg', '100Kg', t, flags=re.IGNORECASE)
    # Fix SO0Kg / SOOKg / SOO0Kg / S00Kg / ?OOKg -> 500Kg
    t = re.sub(r'\b[S?][O0]+Kg\b', '500Kg', t, flags=re.IGNORECASE)
    t = re.sub(r'[?S][O0]{2,3}Kg', '500Kg', t, flags=re.IGNORECASE)
    # Fix 1OKg -> 10Kg
    t = re.sub(r'\b1OKg\b', '10Kg', t, flags=re.IGNORECASE)
    # Fix S000Kgs -> 5000Kgs
    t = re.sub(r'S000\s*Kgs', '5000Kgs', t, flags=re.IGNORECASE)
    t = re.sub(r'(\d+)\s*Kgs\s*-\s*S([0-9]+)\s*Kgs', r'\1Kgs-5\2Kgs', t, flags=re.IGNORECASE)
    # Fix II1 / 111 / Ill in quotation numbers e.g. /II12025/ -> /III2025/
    t = re.sub(r'/(?:II1|111|Ill|IIl|lII)(\d{4})/', r'/III\1/', t)
    # Fix MAWEB -> MAWB
    t = re.sub(r'MAWEB\s+Fee', 'MAWB Fee', t, flags=re.IGNORECASE)
    # Fix MAWB Fee USD S259 -> MAWB Fee USD 52.59
    t = re.sub(r'MAWB\s+Fee[^\n]*(?:USD|usb|usD)\s*S(\d+)', r'MAWB Fee USD 5\1', t, flags=re.IGNORECASE)
    # Fix Tesseract on Linux recognizing USD as usb / usD / Usb / Uusb
    t = re.sub(r'\bU?us[bd]\b', 'USD', t, flags=re.IGNORECASE)
    t = re.sub(r'\busb\b', 'USD', t, flags=re.IGNORECASE)
    t = re.sub(r'Uusb\b', 'USD', t, flags=re.IGNORECASE)
    # Separate rate decimals or integer rates immediately followed by next row without newline
    # e.g. "USD 5,782000Kgs" or "usb 5782000Kgs" -> "5,78 \n2000Kgs"
    t = re.sub(r'(\d+[,.]\d{2}|\d{3,4})([235]\d{3}\s*Kgs?)', r'\1 \n\2', t, flags=re.IGNORECASE)
    t = re.sub(r'(\d+[,.]\d{2})(\d+\s*Kgs?)', r'\1 \n\2', t, flags=re.IGNORECASE)
    t = re.sub(r'(\d+[,.]\d{2}|\d{3,4})(Next|Cargo|MAWB)', r'\1 \n\2', t, flags=re.IGNORECASE)
    return t

INDONESIAN_MONTHS = {
    "januari": "January", "februari": "February", "maret": "March", "april": "April",
    "mei": "May", "juni": "June", "juli": "July", "agustus": "August",
    "september": "September", "oktober": "October", "november": "November", "desember": "December"
}

def parse_date(date_str: str) -> str:
    if not date_str:
        return ""
    # If range like "... sampai dengan 31 Desember 2025", extract end date
    m_range = re.search(r'(?:sampai(?:\s+dengan)?|-|to)\s*([0-9]{1,2}\s+[A-Za-z]+\s+[0-9]{4})', date_str, re.IGNORECASE)
    if m_range:
        date_str = m_range.group(1)

    cleaned = re.sub(r'(\d+)(?:st|nd|rd|th|!h|!|™)', r'\1', date_str, flags=re.IGNORECASE)
    cleaned = cleaned.replace('\\', '').replace('?', 'th').strip()

    # Translate Indonesian month names to English
    for id_m, en_m in INDONESIAN_MONTHS.items():
        cleaned = re.sub(rf'\b{id_m}\b', en_m, cleaned, flags=re.IGNORECASE)

    for fmt in ["%d %B %Y", "%d %b %Y", "%Y-%m-%d", "%d/%m/%Y"]:
        try:
            dt = datetime.strptime(cleaned, fmt)
            return dt.strftime("%Y-%m-%d")
        except ValueError:
            pass
    m = re.search(r'(\d{1,2})\s+([A-Za-z]+)\s+(\d{4})', cleaned)
    if m:
        try:
            dt = datetime.strptime(f"{m.group(1)} {m.group(2)} {m.group(3)}", "%d %B %Y")
            return dt.strftime("%Y-%m-%d")
        except ValueError:
            pass
    return ""

def parse_idr_rate(val_str: str):
    if not val_str or val_str in ['-', '–', '—']:
        return None
    s = re.sub(r'[^\d.,]', '', val_str).strip()
    if not s:
        return None
    cleaned = s.replace('.', '').replace(',', '')
    try:
        return float(cleaned)
    except ValueError:
        return None

def parse_decimal_rate(val_str: str, is_airfreight_per_kg: bool = False, is_handling_thousand: bool = False):
    if not val_str:
        return None
    s = val_str.replace("USD", "").replace("IDR", "").strip()

    # Check if dot was dropped between thousand and decimal e.g. 5.32764 -> 5327.64
    m_split = re.match(r'^(\d+)\.(\d{3})(\d{2})$', s)
    if m_split:
        return float(f"{m_split.group(1)}{m_split.group(2)}.{m_split.group(3)}")

    # Clean non-digit characters except . and ,
    s = re.sub(r'[^\d.,]', '', s)
    if not s:
        return None

    # Handle multiple commas e.g. 4,037,73
    if s.count(',') > 1 and '.' not in s:
        last_comma = s.rfind(',')
        s = s[:last_comma].replace(',', '') + '.' + s[last_comma+1:]
    elif ',' in s and '.' in s:
        if s.rfind(',') > s.rfind('.'):
            s = s.replace('.', '').replace(',', '.')
        else:
            s = s.replace(',', '')
    elif ',' in s:
        s = s.replace(',', '.')

    try:
        val = float(s)
        # If airfreight rate per kg is suspiciously large (e.g. 414.0 or 913.0 instead of 4.14 or 9.13 due to dropped comma in OCR)
        if is_airfreight_per_kg and 50 < val < 10000:
            val = round(val / 100.0, 2)
        # If handling charge is suspiciously small (e.g. 5.327 instead of 5327 due to misplaced separator)
        if is_handling_thousand and val < 100:
            val = round(val * 1000.0, 2)
        return val
    except ValueError:
        return None

def report_progress(percent: int, step: str, stream_mode: bool):
    """Emit JSON progress to stdout when streaming mode is enabled."""
    if stream_mode:
        print(json.dumps({"progress": percent, "step": step}), flush=True)

def extract_pdf_pages_text(pdf_path: str, stream_mode: bool = False):
    pages_text = []
    report_progress(10, "Membuka file PDF dan menganalisis struktur dokumen...", stream_mode)
    with pdfplumber.open(pdf_path) as pdf:
        total_pages = len(pdf.pages)
        for idx, page in enumerate(pdf.pages):
            page_pct = 15 + int(((idx + 0.5) / max(total_pages, 1)) * 55)
            report_progress(page_pct, f"Mengekstrak teks & OCR Halaman {idx+1} dari {total_pages}...", stream_mode)
            txt = page.extract_text() or ""
            has_table_title = any(k in txt.lower() for k in ["biaya", "tarif", "tabel", "charge", "rate", "transportasi", "pricing", "valas"])
            if len(txt.strip()) < 30:
                try:
                    orig = page.to_image(resolution=200).original
                    gray = orig.convert('L')
                    contrasted = ImageEnhance.Contrast(gray).enhance(1.8)
                    txt = pytesseract.image_to_string(contrasted)
                except Exception as e:
                    print(f"Warning: OCR failed on page {idx+1}: {e}", file=sys.stderr)
            elif len(page.images) > 0 and (len(txt.strip()) < 300 or has_table_title):
                try:
                    orig = page.to_image(resolution=300).original
                    ocr_txt = pytesseract.image_to_string(orig)
                    if len(ocr_txt.strip()) > len(txt.strip()):
                        txt = txt + "\n" + ocr_txt
                except Exception as e:
                    print(f"Warning: OCR failed on page {idx+1}: {e}", file=sys.stderr)
            pages_text.append(clean_ocr_text(txt))
    report_progress(72, "Selesai membaca seluruh halaman PDF", stream_mode)
    return pages_text

def parse_quotation_from_pdf(pdf_path: str, stream_mode: bool = False):
    pages = extract_pdf_pages_text(pdf_path, stream_mode=stream_mode)
    report_progress(75, "Menganalisis metadata & struktur quotation...", stream_mode)
    full_text = "\n".join(pages)

    # 1. Metadata
    metadata = {}

    # Quotation / Reference No
    quot_no_m = re.search(r'Ref\.?\s*No\.?\s*([A-Za-z0-9_/]+)', full_text, re.IGNORECASE)
    if quot_no_m:
        metadata["quotation_no"] = quot_no_m.group(1).strip()
    else:
        quot_no_m1 = re.search(r'(\d{3,5}\s*/\s*COM-(?:DOM|EX)/[A-Za-z0-9/]+)', full_text)
        if quot_no_m1:
            metadata["quotation_no"] = re.sub(r'\s+', '', quot_no_m1.group(1))
        else:
            quot_no_m2 = re.search(r'(\d{3,5}\s*/\s*[A-Z0-9_-]+/[A-Z0-9_/-]+)', full_text)
            metadata["quotation_no"] = re.sub(r'\s+', '', quot_no_m2.group(1)) if quot_no_m2 else "DRAFT"

    # Client Name
    client_m = re.search(r'Kepada\s+Yth,?\s*\n\s*([^\n\r]+)', full_text, re.IGNORECASE)
    if client_m:
        metadata["client_name"] = client_m.group(1).strip()
    else:
        client_m2 = re.search(r'(?:Customer|Client)\s*[:]\s*([^\n\r]+?)(?=\s*Shipping|\n)', full_text)
        if client_m2:
            metadata["client_name"] = client_m2.group(1).strip()
        elif "cimb niaga" in full_text.lower():
            metadata["client_name"] = "PT Bank CIMB Niaga, Tbk"
        else:
            metadata["client_name"] = "PT Amman Mineral Nusa Tenggara"

    # Commodity & Shipping Method
    if re.search(r'valas|valuable\s+goods', full_text, re.IGNORECASE):
        metadata["commodity"] = "Valas"
        metadata["shipping_method"] = "Cargo Valas (Door to Door)"
    else:
        com_m = re.search(r'Commodity\s*[:\s]\s*([^\n\r]+)', full_text)
        metadata["commodity"] = com_m.group(1).strip() if com_m else "Silver"

        ship_m = re.search(r'Shipping Method\s*[:\s]\s*([^\n\r]+)', full_text)
        metadata["shipping_method"] = ship_m.group(1).strip() if ship_m else "Air Domestic"

    # Quotation Validity
    val_m_range = re.search(r'Harga\s+Berlaku\s+([^\n\r]+?\s+sampai dengan\s+[^\n\r,]+)', full_text, re.IGNORECASE)
    if val_m_range:
        val_str = val_m_range.group(1).strip()
    else:
        val_m = re.search(r'Quotation Validity\s*[:\s]\s*([^\n\r]+)', full_text)
        val_str = val_m.group(1).strip() if val_m else ""

    metadata["quotation_validity"] = val_str
    metadata["validity_date"] = parse_date(val_str)

    # 4. Routes and Pricing Items
    routes = []
    is_valas_table = bool(re.search(r'Cargo\s+Valas|Layanan\s+Valuable\s+Goods|Valas', full_text, re.IGNORECASE)) and bool(re.search(r'Charge\s*\(Base\s*15kg\)|Transportasi|Add\s+Charge\s+per\s+kg', full_text, re.IGNORECASE))
    is_domestic = "DOM" in metadata["quotation_no"] or "Domestic" in metadata["shipping_method"]

    if is_valas_table:
        KNOWN_ORIGINS = ['Bukit Tinggi', 'Lhokseumawe', 'Jakarta', 'Balikpapan', 'Bandung', 'Banjarmasin', 'Batam', 'Surabaya', 'Medan']

        # Pre-clean multi-line wraps in OCR text
        t = full_text.replace('|', ' ')
        t = re.sub(r'Pematang\s*\n\s*Siantar', 'Pematang Siantar', t, flags=re.IGNORECASE)
        t = re.sub(r'Dinane', 'Tanjung Pinang', t, flags=re.IGNORECASE)
        t = re.sub(r'Tanjung\s*\n\s*Pinang', 'Tanjung Pinang', t, flags=re.IGNORECASE)

        lines = [l.strip() for l in t.splitlines() if l.strip()]
        merged_lines = []
        for line in lines:
            if line.lower() in ['siantar', 'pinang']:
                if merged_lines:
                    merged_lines[-1] = merged_lines[-1] + ' ' + line
                    continue
            merged_lines.append(line)

        seen_routes = set()
        for line in merged_lines:
            m = re.match(r'^\s*(\d{1,2})\s+(.*?)\s+(Darat|Handcarry|Udara)\s+([\d.,]+)\s+([-–—]|[\d.,]+)\s*(.*)$', line, re.IGNORECASE)
            if not m:
                continue
            route_part = m.group(2).strip()
            transport = m.group(3).capitalize()
            base_str = m.group(4).strip()
            add_str = m.group(5).strip()
            remarks = m.group(6).strip()

            if 'siantar' in remarks.lower() and 'pematang' in route_part.lower():
                route_part = re.sub(r'pematang', 'Pematang Siantar', route_part, flags=re.IGNORECASE)
                remarks = re.sub(r'siantar', '', remarks, flags=re.IGNORECASE).strip()
            if 'pinang' in remarks.lower() and 'tanjung' in route_part.lower():
                route_part = re.sub(r'tanjung', 'Tanjung Pinang', route_part, flags=re.IGNORECASE)
                remarks = re.sub(r'pinang', '', remarks, flags=re.IGNORECASE).strip()

            origin = ''
            dest = ''
            for o in KNOWN_ORIGINS:
                if route_part.lower().startswith(o.lower()):
                    origin = o
                    dest = route_part[len(o):].strip()
                    break
            if not origin:
                parts = route_part.split()
                origin = parts[0]
                dest = ' '.join(parts[1:])

            r_key = (origin.lower(), dest.lower(), transport.lower())
            if r_key in seen_routes:
                continue
            seen_routes.add(r_key)

            route_name = f"{origin} - {dest} by {transport}"
            desc = remarks if remarks else f"Layanan Secure Logistics Cargo Valas {origin} - {dest}"

            pricing_items = []
            base_rate = parse_idr_rate(base_str)
            if base_rate is not None:
                pricing_items.append({
                    "charge_name": "Charge (Base 15kg)",
                    "min_value_tier": 0.0,
                    "max_value_tier": 15.0,
                    "rate_amount": base_rate,
                    "is_percentage": False,
                    "currency": "IDR",
                    "charge_unit": "per_shipment",
                    "sort_order": 1
                })

            add_rate = parse_idr_rate(add_str)
            if add_rate is not None:
                pricing_items.append({
                    "charge_name": "Add Charge per kg",
                    "min_value_tier": 15.0,
                    "max_value_tier": None,
                    "rate_amount": add_rate,
                    "is_percentage": False,
                    "currency": "IDR",
                    "charge_unit": "per_kg",
                    "sort_order": len(pricing_items) + 1
                })

            # Check if insurance percentage exists in proposal terms
            m_ins = re.search(r'Asuransi\s+sebesar\s+([0-9.,]+)\s*%', full_text, re.IGNORECASE)
            if m_ins:
                ins_pct = parse_decimal_rate(m_ins.group(1))
                if ins_pct and ins_pct > 0:
                    pricing_items.append({
                        "charge_name": "Secure Transport Asuransi",
                        "min_value_tier": None,
                        "max_value_tier": None,
                        "rate_amount": ins_pct,
                        "is_percentage": True,
                        "currency": None,
                        "charge_unit": "per_shipment",
                        "sort_order": len(pricing_items) + 1
                    })

            routes.append({
                "route_name": route_name,
                "carrier_code": transport,
                "route_type": "domestic",
                "origin_name": origin,
                "destination_name": dest,
                "sort_order": len(routes) + 1,
                "pricing_items": pricing_items
            })
    elif is_domestic:
        route_title_m = re.search(r'Shipment by Air[^\n]+', full_text, re.IGNORECASE)
        route_title = route_title_m.group(0).strip() if route_title_m else "Shipment by Air"

        pricing_items = []
        charge_patterns = [
            ("Base price (per shipment)", r"Base price[^\n]*", "USD", "per_shipment"),
            ("Airfreight/kg", r"Airfreight/kg[^\n]*", "USD", "per_kg"),
            ("Insurance", r"Insurance[^\n]*", "USD", "percentage"),
            ("Vaulting/shipment/night", r"Vaulting/shipment/night[^\n]*", "USD", "per_night"),
            ("Additional Charge Security", r"Additional Charge Security[^\n]*", "USD", "per_shipment"),
        ]

        for charge_name, pat, def_curr, def_unit in charge_patterns:
            m = re.search(pat, full_text, re.IGNORECASE)
            if m:
                line = m.group(0)
                rate_amt = None
                is_percentage = False

                rate_m = re.search(r'USD\s+([0-9.,]+)', line)
                pct_m = re.search(r'([0-9.,]+)\s*%', line)
                if pct_m:
                    is_percentage = True
                    rate_amt = parse_decimal_rate(pct_m.group(1))
                elif rate_m:
                    rate_amt = parse_decimal_rate(rate_m.group(1))

                pricing_items.append({
                    "charge_name": charge_name,
                    "min_value_tier": None,
                    "max_value_tier": None,
                    "rate_amount": rate_amt,
                    "is_percentage": is_percentage,
                    "currency": None if is_percentage else (def_curr or "USD"),
                    "charge_unit": def_unit,
                    "sort_order": len(pricing_items) + 1
                })

        routes.append({
            "route_name": route_title,
            "carrier_code": "GA",
            "route_type": "domestic",
            "origin_name": "Benete",
            "destination_name": "Jakarta/Surabaya",
            "sort_order": 1,
            "pricing_items": pricing_items
        })
    else:
        # International Multi-Route
        # International Multi-Route
        raw_headers = list(re.finditer(r'(?:^|\n)\s*([A-Za-z\s]+)\s*-\s*([A-Za-z\s]+)\s+by\s+([A-Za-z0-9]+)', full_text))
        seen_route_keys = set()
        route_headers = []
        for rh in raw_headers:
            r_key = (rh.group(1).strip().lower(), rh.group(2).strip().lower(), rh.group(3).strip().lower())
            if r_key not in seen_route_keys:
                seen_route_keys.add(r_key)
                route_headers.append(rh)

        carrier_origins = {
            "Jakarta": "CGK", "Surabaya": "SUB", "Denpasar": "DPS", "Lombok": "LOP"
        }
        dest_codes = {
            "Hongkong": "HKG", "Zurich": "ZRH", "Singapore": "SIN", "New Delhi": "DEL",
            "Chennai": "MAA", "Dubai": "DXB", "Mendrisio": "MENDRISIO", "Sydney": "SYD"
        }

        for idx, rh in enumerate(route_headers):
            origin = rh.group(1).strip()
            destination = rh.group(2).strip()
            carrier = rh.group(3).strip()
            route_name = f"{origin} - {destination} by {carrier}"

            start_pos = rh.end()
            end_pos = route_headers[idx + 1].start() if idx + 1 < len(route_headers) else full_text.find("Term and condition")
            if end_pos == -1 or end_pos < start_pos:
                end_pos = len(full_text)

            section_text = full_text[start_pos:end_pos]

            desc_m = re.search(r'EXPORT FROM\s+[A-Z0-9\s]+BY\s+[A-Z0-9]+', section_text, re.IGNORECASE)
            desc = desc_m.group(0).strip() if desc_m else f"EXPORT FROM {origin.upper()} TO {destination.upper()} BY {carrier}"

            pricing_items = []

            # Handling charge tiers
            hc_tiers = [
                ("500Kgs-2000Kgs", r'500\s*Kgs?\s*-\s*2000\s*Kgs?', 500, 2000),
                ("2000Kgs-3000Kgs", r'2000\s*Kgs?\s*-\s*3000\s*Kgs?', 2000, 3000),
                ("3000Kgs-5000Kgs", r'3000\s*Kgs?\s*-\s*5000\s*Kgs?', 3000, 5000),
                ("Next / kg", r'Next\s*/?\s*kgs?', None, None),
                ("Cargo Terminal / kg", r'Cargo\s+Terminal\s*/?\s*kgs?', None, None),
            ]
            for tier_name, pat, min_w, max_w in hc_tiers:
                m = re.search(pat + r'[^\d\n]*(?:USD|IDR|usb|usD|Uusb)?\s*([\d.,]+)', section_text, re.IGNORECASE)
                if m:
                    is_thousand = (min_w is not None and min_w >= 500)
                    amt = parse_decimal_rate(m.group(1), is_handling_thousand=is_thousand)
                    unit = "per_kg" if "/ kg" in tier_name or "/kg" in tier_name else "per_shipment"
                    pricing_items.append({
                        "charge_name": f"Handling Charge {tier_name}",
                        "min_value_tier": float(min_w) if min_w else None,
                        "max_value_tier": float(max_w) if max_w else None,
                        "rate_amount": amt,
                        "is_percentage": False,
                        "currency": "USD",
                        "charge_unit": unit,
                        "sort_order": len(pricing_items) + 1
                    })

            # Airfreight rate tiers
            af_tiers = [
                ("10Kg-99Kg", r'10\s*Kgs?\s*-\s*99\s*Kgs?', 10, 99),
                ("100Kg-499Kg", r'100\s*Kgs?\s*-\s*499\s*(?:Kgs?)?', 100, 499),
                ("500Kg-999Kg", r'500\s*Kgs?\s*-\s*999\s*Kgs?', 500, 999),
                ("1000Kg Up", r'1000\s*Kgs?\s*Up', 1000, None),
                ("MAWB Fee", r'MAWB\s+Fee', None, None),
            ]
            for tier_name, pat, min_w, max_w in af_tiers:
                m = re.search(pat + r'[^\d\n]*(?:USD|IDR|usb|usD|Uusb)?\s*([\d.,]+)', section_text, re.IGNORECASE)
                if m:
                    is_af_pkg = ("MAWB" not in tier_name)
                    amt = parse_decimal_rate(m.group(1), is_airfreight_per_kg=is_af_pkg)
                    unit = "per_shipment" if "MAWB" in tier_name else "per_kg"
                    pricing_items.append({
                        "charge_name": f"Airfreight {tier_name}",
                        "min_value_tier": float(min_w) if min_w else None,
                        "max_value_tier": float(max_w) if max_w else None,
                        "rate_amount": amt,
                        "is_percentage": False,
                        "currency": "USD",
                        "charge_unit": unit,
                        "sort_order": len(pricing_items) + 1
                    })

            routes.append({
                "route_name": route_name,
                "carrier_code": carrier,
                "route_type": "export",
                "origin_name": origin,
                "destination_name": destination,
                "sort_order": idx + 1,
                "pricing_items": pricing_items
            })

    report_progress(82, "Menyusun struktur route dan item tarif...", stream_mode)

    result = {
        "client_name": metadata["client_name"],
        "quotation_no": metadata["quotation_no"],
        "shipping_method": metadata["shipping_method"],
        "commodity": metadata["commodity"],
        "quotation_validity": metadata["quotation_validity"],
        "validity_date": metadata["validity_date"],
        "routes": routes
    }
    report_progress(88, "Ekstraksi PDF berhasil distrukturkan", stream_mode)
    return result

def main():
    if len(sys.argv) < 2:
        print("Usage: python parse_quotation.py <pdf_path> [output_json_path] [--stream-progress]")
        sys.exit(1)

    stream_mode = "--stream-progress" in sys.argv
    args = [a for a in sys.argv[1:] if a != "--stream-progress"]
    pdf_file = args[0]
    output_path = args[1] if len(args) > 1 else None

    res = parse_quotation_from_pdf(pdf_file, stream_mode=stream_mode)

    if output_path:
        with open(output_path, "w", encoding="utf-8") as f:
            json.dump(res, f, indent=2, ensure_ascii=False)
        report_progress(95, "Ekstraksi PDF tersimpan ke file output", stream_mode)
        if not stream_mode:
            print(f"Parsed successfully to {output_path}")
    else:
        print(json.dumps(res, indent=2, ensure_ascii=False))

if __name__ == "__main__":
    main()
