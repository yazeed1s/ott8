# **تكليف الـ Streaming Engineer**

# الهدف

تقييم قدرتك على بناء سير عمل بث مباشر كامل (End-to-End Live Streaming Pipeline) وفهمك النظري لأساسيات وتقنيات البث.

## **التكليف**

## **الجزء الأول: الجزء التطبيقي (Practical Assignment)**

## **المطلوب**

قم ببناء سير عمل بث مباشر يتضمن:

1. الحصول على **إشارة SRT من الإنترنت** (Public SRT test source)
2. إدخال الإشارة إلى **AWS Elemental MediaConnect**
3. تمريرها إلى **AWS Elemental MediaLive** لإجراء Transcoding
4. تغليفها عبر **AWS Elemental MediaPackage**
5. توزيعها عبر CDN (مثل Amazon CloudFront أو أي CDN آخر)
6. ## إنشاء موقع ويب مبسط يحتوي على Video Player يقوم بتشغيل البث

    ## **المتطلبات التفصيلية**

    ### **1️⃣ التقاط الإشارة \- Ingest**

- يفضل استخدام **SRT كبروتوكول ingest**
- توثيق مصدر الإشارة
- شرح إعدادات الـ latency mode المستخدمة

🔎 ملاحظة: يفضل الحصول على إشارة SRT جاهزة من الإنترنت.

في حال عدم توفرها، يمكن استخدام برنامج مثل

OBS Studio

---

### **2️⃣ الضغط \- Transcoding (MediaLive)**

إنشاء ABR Ladder يحتوي على الأقل:

- 1080p
- 720p
- 480p

مع توضيح:

- Bitrate لكل rendition
- GOP structure
- Segment duration
- ## Codec المستخدم

    ### **3️⃣ التجميع \- Packaging (MediaPackage)**

- إنشاء HLS Endpoint
- توضيح:
    - Segment duration
    - Manifest structure
    - نوع الـ packaging المستخدم

    ***

    ### **4️⃣ التوزيع \- CDN Distribution**

- توزيع البث عبر CDN
- شرح إعدادات الكاش
- توضيح TTL
- ## إرفاق رابط التشغيل

    ### **5️⃣ التشغيل \- Simple Web Player**

إنشاء موقع ويب مبسط يتضمن:

- Video Player (HTML5 أو أي مكتبة مناسبة)
- تشغيل الـ HLS stream
- ## توثيق آلية التشغيل

    ## **📦 المطلوبات**

يجب رفع جميع الأعمال على GitHub Repository يتضمن:

- 📄 رسم توضيحي للمعمارية و الهيكلة
- 💻 جميع الأكواد الخاصة بالموقع
- 🛠 أي سكربتات أو إعدادات مستخدمة
- 📝 توثيق كامل داخل README
- 🔗 رابط التشغيل النهائي

جميع الـ diagrams والـ code يجب أن تكون موجودة داخل GitHub

# **(اختياري – نقاط إضافية)**

- بناء كامل البنية باستخدام **Infrastructure as Code**
- تفعيل **LL-HLS** ومقارنته بـ HLS التقليدي
- إضافة مقارنة بين **HLS و DASH**

---

# **الجزء الثاني: الجزء النظري (Conceptual Study)**

---

## **1️⃣ SRT vs WebRTC vs RTMP**

## **2️⃣ HLS vs LL-HLS vs DASH**

## **3️⃣ CMAF وفائدته في البث الحديث**

## **4️⃣ حماية محتوى البث**

## **5️⃣ تقليل الـ Latency وتحسين تجربة المستخدم**

## **6️⃣ مفاهيم إضافية (اختياري)**

- IDR Frames
- GOP
- ABR
- Multi-CDN Strategy

---
