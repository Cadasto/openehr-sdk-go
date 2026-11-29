package instance

// The pools semanticText draws from. Every entry is English, one line and
// not empty. The people are made up; the countries, drugs, procedures,
// diagnoses and tests are real and common.

var givenNames = []string{
	"Alice", "Amara", "Anna", "Ben", "Carlos", "Chloe", "Daniel", "Elena", "Emma", "Ethan",
	"Fatima", "Grace", "Hannah", "Hugo", "Isabel", "Jack", "James", "Julia", "Kenji", "Laura",
	"Leo", "Lucas", "Maria", "Mateo", "Mia", "Nadia", "Noah", "Olivia", "Omar", "Priya",
	"Rosa", "Ruben", "Sara", "Sofia", "Thomas", "Tom", "Yusuf", "Zoe",
}

var familyNames = []string{
	"Adams", "Bakker", "Becker", "Brown", "Carter", "Clarke", "Costa", "Dekker", "Evans", "Fischer",
	"Garcia", "Hall", "Hughes", "Jansen", "Kaur", "Khan", "Klein", "Lopez", "Martin", "Meyer",
	"Mills", "Morgan", "Novak", "Okafor", "Patel", "Peters", "Reed", "Rossi", "Santos", "Schmidt",
	"Silva", "Smith", "Tanaka", "Turner", "Visser", "Walker", "Weber", "Wilson",
}

var pseudonyms = []string{
	"Ace", "Bee", "Birdie", "Buddy", "Chip", "Dot", "Duke", "Freddie", "Ginger", "Jojo",
	"Kit", "Lulu", "Max", "Peanut", "Pip", "Robin", "Scout", "Sunny", "Tiny", "Ziggy",
}

var personTitles = []string{
	"Dr", "Mr", "Mrs", "Ms", "Miss", "Mx", "Prof", "Prof Dr", "Sir", "Dame", "Rev", "Sr",
}

var nameSuffixes = []string{
	"Jr", "Sr", "II", "III", "IV", "PhD", "MD", "MSc", "BSc", "RN", "MBE", "Esq",
}

var groupNames = []string{
	"Thursday Diabetes Support Group", "Riverside Walking Group", "Cardiac Rehab Circle",
	"New Parents Group", "Carers Coffee Morning", "Memory Cafe Group", "Healthy Weight Group",
	"Stroke Survivors Club", "Breathe Easy Group", "Young Adults Peer Group",
	"Chronic Pain Support Group", "Hillside Community Group", "Arthritis Exercise Class",
	"Bereavement Support Circle", "Smoking Cessation Group", "Hearing Loss Club",
	"Parkinson Movement Group", "Antenatal Class", "Men's Health Group", "Wellbeing Choir",
}

var careTeamNames = []string{
	"Community Nursing Team", "Diabetes Care Team", "Heart Failure Team", "Palliative Care Team",
	"Mental Health Crisis Team", "Stroke Rehabilitation Team", "Respiratory Team",
	"Falls Prevention Team", "District Nursing Team", "Memory Assessment Team",
	"Early Intervention Team", "Hospital at Home Team", "Child Development Team",
	"Wound Care Team", "Discharge Planning Team", "Renal Care Team", "Oncology Care Team",
	"Maternity Care Team", "Pain Management Team", "Neighbourhood Care Team",
}

var organisationNames = []string{
	"Riverside General Hospital", "Northfield Medical Centre", "Oakwood Family Practice",
	"Harbour View Clinic", "St Anne's Community Hospital", "Meadowbank Health Centre",
	"Westgate Pharmacy", "Lakeside Rehabilitation Centre", "Greenhill Surgery",
	"Eastbrook Diagnostics", "Bridgeview Dental Practice", "Kingsway Children's Hospital",
	"Elmwood Care Home", "Southport Physiotherapy", "Hillcrest Mental Health Services",
	"Central City Laboratory", "Maple Street Health Centre", "Seaview Hospice",
	"Valley Medical Group", "Parkside Eye Clinic", "Brookfield Community Health Trust",
	"Ashford Imaging Centre", "Cedar Lane Practice", "Summit Orthopaedic Clinic",
}

var roleNames = []string{
	"General practitioner", "Registered nurse", "Pharmacist", "Physiotherapist", "Cardiologist",
	"Midwife", "Care coordinator", "Social worker", "Dietitian", "Occupational therapist",
	"Paediatrician", "Radiographer", "Psychologist", "Practice manager", "Nurse practitioner",
	"Healthcare assistant", "Speech therapist", "Surgeon", "Anaesthetist", "Receptionist",
}

var streets = []string{
	"High Street", "Station Road", "Church Lane", "Park Avenue", "Mill Road", "Victoria Street",
	"Green Lane", "Kings Road", "Queen Street", "Main Street", "Elm Grove", "Oak Avenue",
	"Bridge Street", "Riverside Walk", "Market Square", "Orchard Close", "Meadow Way",
	"Hillside Drive", "Willow Crescent", "Chestnut Road", "Harbour Road", "Castle Street",
	"School Lane", "Albert Road", "Garden Terrace",
}

var cities = []string{
	"London", "Manchester", "Edinburgh", "Dublin", "Amsterdam", "Rotterdam", "Utrecht", "Berlin",
	"Hamburg", "Munich", "Vienna", "Zurich", "Brussels", "Paris", "Lyon", "Madrid", "Lisbon",
	"Rome", "Copenhagen", "Stockholm", "Oslo", "Helsinki", "Prague", "Warsaw", "Toronto",
	"Melbourne", "Auckland", "Cape Town", "Singapore", "Boston",
}

var districts = []string{
	"Kent", "Surrey", "Devon", "Yorkshire", "Cornwall", "Norfolk", "Cheshire", "Somerset",
	"Lancashire", "Essex", "Dorset", "Cumbria", "Oxfordshire", "Derbyshire", "Suffolk",
	"Hampshire", "Wiltshire", "Shropshire", "Kildare", "Galway",
}

var states = []string{
	"California", "Texas", "Ontario", "Quebec", "Victoria", "Queensland", "New South Wales",
	"Bavaria", "Saxony", "Hesse", "North Holland", "Utrecht", "Gelderland", "Tyrol",
	"Catalonia", "Andalusia", "Tuscany", "Scotland", "Wales", "British Columbia",
}

var countries = []string{
	"Argentina", "Australia", "Austria", "Belgium", "Brazil", "Canada", "Chile", "China",
	"Croatia", "Czech Republic", "Denmark", "Egypt", "Finland", "France", "Germany", "Ghana",
	"Greece", "India", "Indonesia", "Ireland", "Italy", "Japan", "Kenya", "Mexico", "Morocco",
	"Netherlands", "New Zealand", "Nigeria", "Norway", "Poland", "Portugal", "Singapore",
	"South Africa", "South Korea", "Spain", "Sweden", "Switzerland", "Turkey", "United Kingdom",
	"United States",
}

var urlPaths = []string{
	"map", "contact", "about", "location", "directions", "services", "appointments", "clinic",
	"patients", "visitors", "team", "parking", "opening-hours", "referrals", "pharmacy",
}

var qualifications = []string{
	"MBBS", "MD", "BSc Nursing", "MSc Nursing", "PharmD", "BPharm", "MRCP", "FRCS", "MRCGP",
	"BSc Physiotherapy", "RN", "RM", "PhD", "MPH", "DClinPsy", "BSc Dietetics",
	"Diploma in Midwifery", "MSc Public Health", "BDS", "FRCA",
}

var relationships = []string{
	"Mother", "Father", "Spouse", "Partner", "Son", "Daughter", "Sister", "Brother",
	"Grandmother", "Grandfather", "Aunt", "Uncle", "Niece", "Nephew", "Cousin", "Guardian",
	"Friend", "Neighbour", "Carer", "Stepmother",
}

var notes = []string{
	"Patient reports feeling well today.",
	"No further concerns raised.",
	"Discussed with the patient and family.",
	"Review again at the next appointment.",
	"Information leaflet given.",
	"Patient prefers morning appointments.",
	"Symptoms improving since last visit.",
	"Results explained to the patient.",
	"Follow-up arranged in two weeks.",
	"Patient declined further investigation.",
	"Advised to return if symptoms worsen.",
	"Medication reviewed and unchanged.",
	"Interpreter present during consultation.",
	"Patient understands the plan.",
	"Consent obtained verbally.",
	"Seen with a family member present.",
	"Referral letter sent.",
	"Observations within normal limits.",
	"Plan agreed with the care team.",
	"Mild discomfort reported, no distress.",
	"Patient was calm and cooperative.",
	"Previous record reviewed.",
}

var models = []string{
	"AccuSense 300", "CareLink Pro", "VitaTrack 2", "PulseView X1", "ThermoScan 5",
	"FlowMate 200", "OxiCheck Mini", "CardioLine 12", "GlucoStar Plus", "InfuSafe 400",
	"SonoClear 7", "ResPira 20", "NeuroPad S", "BPmaster 650", "ScanLite 3",
	"MedPump 90", "SafeStep 1", "VentaCare 5", "DermaView 2", "AudioTest 300",
}

var manufacturers = []string{
	"Northwind Medical", "Acme Health Devices", "Bluebird Diagnostics", "Contoso Medical",
	"Helix Instruments", "Orion Healthcare", "Summit Biomedical", "Vertex Devices",
	"Meridian Medical Systems", "Polaris Labs", "Redwood Medical", "Sapphire Diagnostics",
	"Titan Health Equipment", "Unity Medical", "Zephyr Instruments", "Aurora Biotech",
	"Beacon Devices", "Crescent Medical", "Delta Care Systems", "Evergreen Diagnostics",
}

var deviceNames = []string{
	"Infusion pump", "Blood pressure monitor", "Pulse oximeter", "Glucose meter", "Thermometer",
	"Weighing scale", "Nebuliser", "Ventilator", "ECG monitor", "Syringe driver",
	"Hearing aid", "Insulin pen", "Peak flow meter", "Wheelchair", "Walking frame",
	"Pacemaker", "Urinary catheter", "Oxygen concentrator", "CPAP machine", "Stethoscope",
	"Defibrillator", "Spirometer",
}

var medications = []string{
	"Amoxicillin 500 mg capsule", "Paracetamol 500 mg tablet", "Ibuprofen 400 mg tablet",
	"Metformin 500 mg tablet", "Atorvastatin 20 mg tablet", "Simvastatin 40 mg tablet",
	"Amlodipine 5 mg tablet", "Lisinopril 10 mg tablet", "Ramipril 5 mg capsule",
	"Bisoprolol 2.5 mg tablet", "Metoprolol 50 mg tablet", "Omeprazole 20 mg capsule",
	"Lansoprazole 30 mg capsule", "Levothyroxine 50 microgram tablet", "Salbutamol 100 microgram inhaler",
	"Prednisolone 5 mg tablet", "Furosemide 40 mg tablet", "Warfarin 3 mg tablet",
	"Apixaban 5 mg tablet", "Clopidogrel 75 mg tablet", "Aspirin 75 mg tablet",
	"Sertraline 50 mg tablet", "Citalopram 20 mg tablet", "Amitriptyline 10 mg tablet",
	"Gabapentin 300 mg capsule", "Codeine 30 mg tablet", "Morphine 10 mg/5 mL oral solution",
	"Doxycycline 100 mg capsule", "Clarithromycin 500 mg tablet", "Nitrofurantoin 100 mg capsule",
	"Insulin glargine 100 units/mL injection", "Losartan 50 mg tablet", "Cetirizine 10 mg tablet",
	"Folic acid 5 mg tablet", "Ferrous sulfate 200 mg tablet", "Colecalciferol 800 unit capsule",
}

var doseDirections = []string{
	"1 tablet once daily", "1 tablet twice daily", "2 tablets three times daily",
	"1 capsule every 8 hours", "1 tablet in the morning", "1 tablet at night",
	"2 puffs when required", "5 mL four times daily", "1 tablet every 4 to 6 hours when required",
	"Apply thinly twice daily", "1 drop in each eye twice daily", "10 units at bedtime",
	"1 tablet weekly on the same day", "Half a tablet once daily", "1 sachet daily with water",
	"1 tablet with food twice daily", "2 tablets immediately, then 1 daily",
	"1 patch every 72 hours", "1 injection every 4 weeks", "1 capsule before breakfast",
}

var routes = []string{
	"Oral", "Intravenous", "Intramuscular", "Subcutaneous", "Topical", "Inhalation",
	"Sublingual", "Rectal", "Nasal", "Ophthalmic", "Otic", "Transdermal", "Vaginal",
	"Buccal", "Intradermal",
}

var procedures = []string{
	"Appendicectomy", "Laparoscopic cholecystectomy", "Total hip replacement",
	"Total knee replacement", "Cataract extraction", "Colonoscopy", "Upper GI endoscopy",
	"Coronary angiography", "Percutaneous coronary intervention", "Caesarean section",
	"Tonsillectomy", "Inguinal hernia repair", "Carpal tunnel release", "Skin biopsy",
	"Wound debridement", "Arthroscopy of knee", "Bronchoscopy", "Lumbar puncture",
	"Cystoscopy", "Hysterectomy", "Excision of skin lesion", "Insertion of pacemaker",
	"Tooth extraction", "Blood transfusion", "Physiotherapy session", "Echocardiography",
	"Chest X-ray", "MRI of brain", "CT of abdomen", "Ultrasound of abdomen",
}

var diagnoses = []string{
	"Essential hypertension", "Type 2 diabetes mellitus", "Asthma",
	"Chronic obstructive pulmonary disease", "Atrial fibrillation", "Heart failure",
	"Coronary artery disease", "Hypothyroidism", "Hyperlipidaemia", "Osteoarthritis of knee",
	"Rheumatoid arthritis", "Osteoporosis", "Depression", "Generalised anxiety disorder",
	"Migraine", "Epilepsy", "Chronic kidney disease", "Urinary tract infection",
	"Community-acquired pneumonia", "Acute bronchitis", "Gastro-oesophageal reflux disease",
	"Iron deficiency anaemia", "Low back pain", "Eczema", "Psoriasis", "Gout",
	"Obesity", "Sleep apnoea", "Cellulitis", "Otitis media", "Allergic rhinitis",
	"Irritable bowel syndrome", "Dementia", "Parkinson's disease", "Stroke", "Glaucoma",
	"Cataract", "Benign prostatic hyperplasia", "Vitamin D deficiency", "Influenza",
}

var symptoms = []string{
	"Headache", "Fever", "Cough", "Shortness of breath", "Chest pain", "Nausea", "Vomiting",
	"Diarrhoea", "Fatigue", "Dizziness", "Sore throat", "Abdominal pain", "Back pain",
	"Joint pain", "Rash", "Itching", "Loss of appetite", "Loss of smell", "Palpitations",
	"Swollen ankles", "Muscle aches", "Chills", "Runny nose", "Insomnia", "Wheezing",
}

var labTests = []string{
	"Full blood count", "Haemoglobin", "White cell count", "Platelet count", "Sodium",
	"Potassium", "Creatinine", "Urea", "eGFR", "Glucose", "HbA1c", "Total cholesterol",
	"HDL cholesterol", "LDL cholesterol", "Triglycerides", "ALT", "AST", "Alkaline phosphatase",
	"Bilirubin", "Albumin", "C-reactive protein", "TSH", "Free T4", "Ferritin",
	"Vitamin B12", "Folate", "INR", "Troponin T", "Urine culture", "Blood culture",
	"Vitamin D", "PSA",
}

var bodySites = []string{
	"Left arm", "Right arm", "Left leg", "Right leg", "Chest", "Abdomen", "Lower back",
	"Upper back", "Head", "Neck", "Left knee", "Right knee", "Left hip", "Right hip",
	"Left shoulder", "Right shoulder", "Left hand", "Right hand", "Left foot", "Right foot",
	"Left ear", "Right ear", "Left eye", "Right eye", "Throat", "Forehead", "Left wrist",
	"Right wrist", "Sacrum", "Upper lip",
}

var specimens = []string{
	"Venous blood", "Arterial blood", "Capillary blood", "Serum", "Plasma", "Urine",
	"Midstream urine", "Sputum", "Throat swab", "Nasopharyngeal swab", "Wound swab", "Stool",
	"Cerebrospinal fluid", "Tissue biopsy", "Saliva", "Pleural fluid", "Synovial fluid",
	"Skin scraping", "Vaginal swab", "Bone marrow",
}

var causativeAgents = []string{
	"Penicillin", "Amoxicillin", "Aspirin", "Ibuprofen", "Codeine", "Sulfonamide", "Latex",
	"Peanut", "Tree nuts", "Shellfish", "Egg", "Cow's milk", "Wheat", "Soy", "Sesame",
	"Bee venom", "Wasp venom", "House dust mite", "Grass pollen", "Cat dander",
	"Dog dander", "Iodinated contrast", "Nickel", "Adhesive plaster", "Fish",
}

var manifestations = []string{
	"Urticaria", "Rash", "Angioedema", "Anaphylaxis", "Wheezing", "Itching", "Nausea",
	"Vomiting", "Diarrhoea", "Abdominal cramps", "Swollen lips", "Shortness of breath",
	"Hypotension", "Sneezing", "Watery eyes", "Flushing", "Dizziness", "Headache",
	"Throat tightness", "Blistering",
}

var vaccines = []string{
	"Influenza vaccine", "COVID-19 vaccine", "Pneumococcal vaccine", "Tetanus vaccine",
	"Diphtheria, tetanus and pertussis vaccine", "Measles, mumps and rubella vaccine",
	"Hepatitis A vaccine", "Hepatitis B vaccine", "Human papillomavirus vaccine",
	"Shingles vaccine", "Meningococcal ACWY vaccine", "Meningococcal B vaccine",
	"Rotavirus vaccine", "Polio vaccine", "Varicella vaccine", "Typhoid vaccine",
	"Yellow fever vaccine", "Rabies vaccine", "BCG vaccine", "RSV vaccine",
}

var clinicalReasons = []string{
	"Routine review", "Suspected infection", "Chest pain", "Shortness of breath",
	"Follow-up of abnormal result", "Medication review", "Pre-operative assessment",
	"Monitoring of chronic condition", "Fall at home", "New symptoms", "Screening",
	"Pain management", "Wound check", "Blood pressure control", "Diabetes review",
	"Vaccination", "Second opinion", "Worsening symptoms", "Post-discharge follow-up",
	"Patient request",
}

var specialties = []string{
	"General practice", "Cardiology", "Respiratory medicine", "Endocrinology",
	"Gastroenterology", "Neurology", "Nephrology", "Oncology", "Haematology", "Rheumatology",
	"Dermatology", "Ophthalmology", "Otolaryngology", "Orthopaedics", "General surgery",
	"Urology", "Obstetrics and gynaecology", "Paediatrics", "Psychiatry", "Geriatric medicine",
	"Emergency medicine", "Radiology", "Anaesthetics", "Physiotherapy", "Palliative care",
}

var units = []string{
	"tablet", "capsule", "mL", "mg", "microgram", "unit", "puff", "drop", "sachet", "patch",
	"ampoule", "vial", "dose", "application", "suppository", "lozenge", "spray", "g",
}
